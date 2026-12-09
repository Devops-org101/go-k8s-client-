package main

import (
	"context"
	"fmt"
	"log"

	k8sclient "github.com/Devops-org101/k8s-clientk8sclient"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func main() {

	// Option 1: Default kubeconfig
	clientset, err := k8sclient.NewClient()

	// Option 2: Custom kubeconfig
	// clientset, err := k8sclient.NewClient("C:/Users/Vishal/.kube/config")

	if err != nil {
		log.Fatal(err)
	}

	namespaces, err := clientset.CoreV1().
		Namespaces().
		List(context.Background(), metav1.ListOptions{})

	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("Connected to Kubernetes cluster!")

	for _, namespace := range namespaces.Items {
		fmt.Println(namespace.Name)
	}
}
