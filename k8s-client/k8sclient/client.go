package k8sclient

import (
	"fmt"
	"os"
	"path/filepath"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func NewClient(configPath ...string) (*kubernetes.Clientset, error) {

	var kubeconfig string

	if len(configPath) > 1 {
		return nil, fmt.Errorf("expected at most one kubeconfig path, got %d", len(configPath))
	}

	if len(configPath) > 0 && configPath[0] != "" {
		// Use the provided kubeconfig path
		kubeconfig = configPath[0]
	} else {
		// Use the default kubeconfig from home directory
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to get home directory: %w", err)
		}

		kubeconfig = filepath.Join(homeDir, ".kube", "config")
	}

	// Load Kubernetes configuration
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig: %w", err)
	}

	// Create Kubernetes clientset
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create Kubernetes client: %w", err)
	}

	return clientset, nil
}
