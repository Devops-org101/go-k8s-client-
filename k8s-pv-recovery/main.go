package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func recoverPV(ctx context.Context, clientset *kubernetes.Clientset, name string) error {

	pvClient := clientset.CoreV1().PersistentVolumes()

	pv, err := pvClient.Get(
		ctx,
		name,
		metav1.GetOptions{},
	)

	if err != nil {
		return err
	}

	// Verify PV phase
	if pv.Status.Phase != corev1.VolumeReleased {
		return fmt.Errorf("PV is not Released")
	}

	// Verify reclaim policy
	if pv.Spec.PersistentVolumeReclaimPolicy !=
		corev1.PersistentVolumeReclaimRetain {

		return fmt.Errorf("PV reclaim policy is not Retain")
	}

	// Verify claimRef exists
	if pv.Spec.ClaimRef == nil {
		return fmt.Errorf("PV has no claimRef")
	}

	// Check whether the old PVC still exists
	claim := pv.Spec.ClaimRef

	if claim.Namespace == "" || claim.Name == "" {
		return fmt.Errorf("incomplete old PVC reference")
	}

	oldPVC, err := clientset.CoreV1().
		PersistentVolumeClaims(claim.Namespace).
		Get(ctx, claim.Name, metav1.GetOptions{})

	if err == nil {
		return fmt.Errorf(
			"PVC %s/%s still exists (UID %s); refusing recovery",
			claim.Namespace,
			claim.Name,
			oldPVC.UID,
		)
	}

	// Only proceed if PVC is confirmed absent
	if !apierrors.IsNotFound(err) {
		return fmt.Errorf("cannot verify old PVC deletion: %w", err)
	}

	// JSON Patch with preconditions prevents clearing a
	// different claimRef if the PV changes concurrently.
	patch := []map[string]interface{}{
		{
			"op":    "test",
			"path":  "/metadata/resourceVersion",
			"value": pv.ResourceVersion,
		},
		{
			"op":   "remove",
			"path": "/spec/claimRef",
		},
	}

	patchBytes, err := json.Marshal(patch)
	if err != nil {
		return err
	}

	_, err = pvClient.Patch(
		ctx,
		name,
		types.JSONPatchType,
		patchBytes,
		metav1.PatchOptions{},
	)

	return err
}

func main() {

	//get the user home directory
	userHome, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}

	//set the default kubeconfig path
	defaultKubeconfigPath := filepath.Join(userHome, ".kube", "config")

	//set the flags to get the kubeconfig path from the command line
	kubeconfig := flag.String("kubeconfig", defaultKubeconfigPath, "path to kubeconfig file")

	//set the flags to get the apply and pv name from the command line
	apply := flag.Bool("apply", false, "apply the changes")
	pvName := flag.String("pv", "", "name of the persistent volume")

	flag.Parse()

	//load the kubeconfig file
	clientConfig, err := clientcmd.BuildConfigFromFlags("", *kubeconfig)
	if err != nil {
		log.Fatal(err)
	}

	//create the kubernetes clientset
	clientset, err := kubernetes.NewForConfig(clientConfig)
	if err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	fmt.Println("Connected to Kubernetes")

	// Get all PVs
	pvList, err := clientset.CoreV1().
		PersistentVolumes().
		List(ctx, metav1.ListOptions{})

	if err != nil {
		log.Fatal(err)
	}

	releasedPvs := 0

	//fmt.Println(pvList)

	//list the released PVs and apply the recovery patch to the specified PV
	for _, pv := range pvList.Items {

		if pv.Status.Phase != corev1.VolumeReleased {
			continue
		}

		releasedPvs++
		fmt.Printf(
			"\nReleased PV: %s\n",
			pv.Name,
		)

		fmt.Printf(
			"Reclaim Policy: %s\n",
			pv.Spec.PersistentVolumeReclaimPolicy,
		)

		if pv.Spec.ClaimRef != nil {
			fmt.Printf(
				"Old PVC: %s/%s\n",
				pv.Spec.ClaimRef.Namespace,
				pv.Spec.ClaimRef.Name,
			)
		}

		if !*apply {
			fmt.Println("DRY RUN: No changes made")
			continue
		}

		if *pvName != pv.Name {
			continue
		}

		err := recoverPV(ctx, clientset, pv.Name)

		if err != nil {
			log.Printf("Recovery failed: %v", err)
			continue
		}

	}

	if releasedPvs == 0 {
		fmt.Println("No released PV found")
	}
}
