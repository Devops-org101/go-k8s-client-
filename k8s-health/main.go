package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func healthSeverity(health string) int {
	switch health {
	case "UNHEALTHY":
		return 3

	case "DEGRADED":
		return 2

	case "HEALTHY":
		return 1

	default:
		return 0
	}
}

func getContainerHealth(status corev1.ContainerStatus) (string, string) {

	// Container is waiting.
	if status.State.Waiting != nil {

		reason := status.State.Waiting.Reason

		if reason == "" {
			reason = "Waiting"
		}

		return "UNHEALTHY", reason
	}

	// Container is currently terminated.
	if status.State.Terminated != nil {

		terminated := status.State.Terminated

		return "UNHEALTHY",
			fmt.Sprintf(
				"%s (exit=%d)",
				terminated.Reason,
				terminated.ExitCode,
			)
	}

	// Container is running.
	if status.State.Running != nil {

		if !status.Ready {
			return "DEGRADED", "Running but not ready"
		}

		// Look at the previous container instance.
		if status.LastTerminationState.Terminated != nil {

			last := status.LastTerminationState.Terminated

			if last.Reason == "OOMKilled" {
				return "DEGRADED",
					fmt.Sprintf(
						"Previously OOMKilled (exit=%d, restarts=%d)",
						last.ExitCode,
						status.RestartCount,
					)
			}
		}

		if status.RestartCount >= 5 {
			return "DEGRADED",
				fmt.Sprintf(
					"High restart count: %d",
					status.RestartCount,
				)
		}

		return "HEALTHY", "Running"
	}

	return "UNKNOWN", "Unknown container state"
}

func main() {

	//find users home directory
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("Unable to find home directory: %v\n", err)
		os.Exit(1)
	}

	//default kubeconfig path
	defaultkubeconfig := filepath.Join(home, ".kube", "config")

	kubeconfig := flag.String("kubeconfig", defaultkubeconfig, "(optional) absolute path to the kubeconfig file")
	namespace := flag.String("namespace", "default", "(optional) namespace to check pods in")
	flag.Parse()

	fmt.Printf("Using kubeconfig: %s\n", *kubeconfig)

	//load kubeconfig
	config, err := clientcmd.BuildConfigFromFlags("", *kubeconfig)
	if err != nil {
		fmt.Printf("Unable to load kubeconfig: %v\n", err)
		os.Exit(1)
	}

	//create kubernetes clientset
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		fmt.Printf("Unable to create clientset: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Clientset created successfully and connected to cluster\n")

	//Request the list of namespaces
	namespaces, err := clientset.CoreV1().Namespaces().List(context.Background(), metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Unable to list namespaces: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nNamespaces:\n\n")
	for _, ns := range namespaces.Items {
		fmt.Printf("%-40s\n", ns.Name)
	}

	//Request the list of pods in the specified namespace
	pods, err := clientset.CoreV1().Pods(*namespace).List(context.Background(), metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Unable to list pods in namespace %s: %v\n", *namespace, err)
		os.Exit(1)
	}

	fmt.Printf(
		"%-35s %-12s %-12s %-25s\n",
		"NAME",
		"POD PHASE",
		"HEALTH",
		"REASON",
	)

	fmt.Println("------------------------------------------------------------------------------------")

	for _, pod := range pods.Items {

		health := "UNKNOWN"
		reason := "No container status"

		for _, containerStatus := range pod.Status.ContainerStatuses {

			containerHealth, containerReason := getContainerHealth(containerStatus)

			if healthSeverity(containerHealth) > healthSeverity(health) {
				health = containerHealth
				reason = containerReason
			}
		}

		fmt.Printf(
			"%-35s %-12s %-12s %-25s\n",
			pod.Name,
			pod.Status.Phase,
			health,
			reason,
		)
	}

}
