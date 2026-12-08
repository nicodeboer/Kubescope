package kube

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestStreamLogs(t *testing.T) {
	// The fake clientset answers every log request with "fake logs".
	client := fake.NewClientset(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "p", Namespace: "ns"}})
	var got []string
	err := streamLogs(context.Background(), client, LogOptions{Namespace: "ns", Pod: "p"}, 10*time.Millisecond, func(lines []string) {
		got = append(got, lines...)
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, "|") != "fake logs" {
		t.Fatalf("got %q", got)
	}
}
