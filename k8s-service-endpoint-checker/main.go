package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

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

	//set the flags to get the namespace and set default namespace to ""
	namespace := flag.String("namespace", "", "namespace to check pods in")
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

	fmt.Println("Connected to Kubernetes")

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	//List Services across all namespaces
	services, err := clientset.CoreV1().
		Services(*namespace).
		List(ctx, metav1.ListOptions{})

	if err != nil {
		log.Fatal(err)
	}

	//List EndpointSlices across all namespaces
	slices, err := clientset.DiscoveryV1().
		EndpointSlices(*namespace).
		List(ctx, metav1.ListOptions{})

	if err != nil {
		log.Fatal(err)
	}

	// Step 6: Index EndpointSlices by namespace/service
	sliceMap := make(map[string][]discoveryv1.EndpointSlice)

	for _, slice := range slices.Items {

		serviceName := slice.Labels[discoveryv1.LabelServiceName]

		if serviceName == "" {
			continue
		}

		key := slice.Namespace + "/" + serviceName

		sliceMap[key] = append(
			sliceMap[key],
			slice,
		)
	}

	writer := tabwriter.NewWriter(
		os.Stdout,
		0, 0, 3, ' ', 0,
	)

	fmt.Fprintln(
		writer,
		"NAMESPACE\tSERVICE\tTYPE\tSTATUS",
	)

	// Step 7: Inspect every Service
	for _, svc := range services.Items {

		// ExternalName Services do not use normal endpoints
		if svc.Spec.Type == corev1.ServiceTypeExternalName {
			continue
		}

		key := svc.Namespace + "/" + svc.Name

		serviceSlices := sliceMap[key]

		totalEndpoints := 0
		readyEndpoints := 0

		for _, slice := range serviceSlices {

			for _, endpoint := range slice.Endpoints {

				totalEndpoints++

				// Nil Ready is treated as ready for
				// the EndpointSlice readiness condition.
				if endpoint.Conditions.Ready == nil ||
					*endpoint.Conditions.Ready {

					readyEndpoints++
				}
			}
		}

		status := "HEALTHY"

		switch {
		case totalEndpoints == 0:
			status = "NO_ENDPOINTS"

		case readyEndpoints == 0:
			status = "NO_READY_ENDPOINTS"
		}

		// Only display Services with endpoint problems
		if status == "HEALTHY" {
			continue
		}

		fmt.Fprintf(
			writer,
			"%s\t%s\t%s\t%s\n",
			svc.Namespace,
			svc.Name,
			svc.Spec.Type,
			status,
		)
	}

	writer.Flush()

}
