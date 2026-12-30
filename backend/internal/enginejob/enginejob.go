// Package enginejob starts a Job now from one of our CronJobs (the engine's, the Movies job's) through the
// Kubernetes API, as `kubectl create job --from=cronjob/...` does.
package enginejob

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"
)

// ErrRunning means a Job of the engine's CronJob has not finished yet.
var ErrRunning = errors.New("a rating run is already going")

// ErrNotRunning means none of the engine's Jobs is going, so there is nothing to stop.
var ErrNotRunning = errors.New("no rating run is going")

// ErrNotSetUp means this API has no engine CronJob to start runs from.
var ErrNotSetUp = errors.New("starting runs is not set up here")

// Starter creates engine Jobs in one namespace from one CronJob.
type Starter struct {
	API       string // the API server's base URL
	Namespace string
	CronJob   string
	Token     func() (string, error) // read on each call, as the cluster rotates it
	Client    *http.Client
	// Container names the container, an init container too, that StartWith's args go to; the first container
	// when empty.
	Container string
	// Overlap lets StartWith start a Job while another of the CronJob's has not finished.
	Overlap bool

	mu sync.Mutex // one start at a time, so two clicks cannot start two runs
}

// serviceAccount is where Kubernetes mounts a pod's token and the cluster's CA.
const serviceAccount = "/var/run/secrets/kubernetes.io/serviceaccount/"

// InCluster returns a Starter for a CronJob in the pod's own namespace that uses the pod's service account,
// or an error outside a cluster.
func InCluster(cronJob string) (*Starter, error) {
	host, port := os.Getenv("KUBERNETES_SERVICE_HOST"), os.Getenv("KUBERNETES_SERVICE_PORT")
	if host == "" || port == "" {
		return nil, errors.New("not running in a cluster: KUBERNETES_SERVICE_HOST is not set")
	}
	ns, err := os.ReadFile(serviceAccount + "namespace")
	if err != nil {
		return nil, fmt.Errorf("reading the pod's namespace: %w", err)
	}
	namespace := string(bytes.TrimSpace(ns))
	ca, err := os.ReadFile(serviceAccount + "ca.crt")
	if err != nil {
		return nil, fmt.Errorf("reading the cluster CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		return nil, errors.New("the cluster CA file holds no certificate")
	}
	return &Starter{
		API: "https://" + net.JoinHostPort(host, port), Namespace: namespace, CronJob: cronJob,
		Token: func() (string, error) {
			b, err := os.ReadFile(serviceAccount + "token")
			return string(bytes.TrimSpace(b)), err
		},
		Client: &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}},
	}, nil
}

// cronJob is the part of a CronJob a Job is made from.
type cronJob struct {
	Metadata struct {
		Name string `json:"name"`
		UID  string `json:"uid"`
	} `json:"metadata"`
	Spec struct {
		JobTemplate struct {
			Metadata struct {
				Labels      map[string]string `json:"labels,omitempty"`
				Annotations map[string]string `json:"annotations,omitempty"`
			} `json:"metadata"`
			Spec json.RawMessage `json:"spec"`
		} `json:"jobTemplate"`
	} `json:"spec"`
}

// jobList is the part of a Job list that says which Jobs are the CronJob's and whether they finished.
type jobList struct {
	Items []struct {
		Metadata struct {
			Name            string     `json:"name"`
			OwnerReferences []ownerRef `json:"ownerReferences"`
		} `json:"metadata"`
		Status struct {
			Conditions []condition `json:"conditions"`
		} `json:"status"`
	} `json:"items"`
}

// Rankings are the rankings a rating run rates, in order: Standard, the most read, first.
var Rankings = []string{"community", "superblitz", "community_superblitz"}

// Start creates one engine Job that rates each of Rankings, as StartWith does.
func (s *Starter) Start(ctx context.Context) (string, error) {
	return s.StartWith(ctx, append([]string{"--ranking"}, Rankings...)...)
}

// StartWith creates a Job from the CronJob's template, with args after the template's own, and returns its
// name. It returns ErrRunning when one of the CronJob's Jobs, scheduled or started by hand, has not finished,
// unless Overlap is set.
func (s *Starter) StartWith(ctx context.Context, args ...string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := s.Token()
	if err != nil {
		return "", fmt.Errorf("reading the service account token: %w", err)
	}
	base := s.API + "/apis/batch/v1/namespaces/" + s.Namespace
	var cj cronJob
	if err := s.call(ctx, token, http.MethodGet, base+"/cronjobs/"+s.CronJob, nil, &cj); err != nil {
		return "", err
	}
	if !s.Overlap {
		going, err := s.unfinished(ctx, token)
		if err != nil {
			return "", err
		}
		if len(going) > 0 {
			return "", ErrRunning
		}
	}
	annotations := map[string]string{"cronjob.kubernetes.io/instantiate": "manual"}
	for k, v := range cj.Spec.JobTemplate.Metadata.Annotations {
		annotations[k] = v
	}
	spec, err := withArgs(cj.Spec.JobTemplate.Spec, args, s.Container)
	if err != nil {
		return "", fmt.Errorf("building the job: %w", err)
	}
	job := map[string]any{
		"apiVersion": "batch/v1", "kind": "Job",
		"metadata": map[string]any{
			"generateName": s.CronJob + "-admin-", "labels": cj.Spec.JobTemplate.Metadata.Labels, "annotations": annotations,
			"ownerReferences": []map[string]any{{
				"apiVersion": "batch/v1", "kind": "CronJob", "name": cj.Metadata.Name, "uid": cj.Metadata.UID, "controller": true,
			}},
		},
		"spec": spec,
	}
	body, err := json.Marshal(job)
	if err != nil {
		return "", fmt.Errorf("building the job: %w", err)
	}
	var created struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if err := s.call(ctx, token, http.MethodPost, base+"/jobs", body, &created); err != nil {
		return "", err
	}
	return created.Metadata.Name, nil
}

// withArgs appends extra to the args of a Job spec's container named container, among its init containers and
// containers, or of its first container when container is "".
func withArgs(raw json.RawMessage, extra []string, container string) (json.RawMessage, error) {
	if len(extra) == 0 {
		return raw, nil
	}
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	tmpl, _ := spec["template"].(map[string]any)
	podSpec, _ := tmpl["spec"].(map[string]any)
	inits, _ := podSpec["initContainers"].([]any)
	containers, _ := podSpec["containers"].([]any)
	if len(containers) == 0 {
		return nil, fmt.Errorf("the job template has no containers")
	}
	target, _ := containers[0].(map[string]any)
	if container != "" {
		target = nil
		for _, c := range append(slices.Clone(inits), containers...) {
			if m, _ := c.(map[string]any); m["name"] == container {
				target = m
				break
			}
		}
		if target == nil {
			return nil, fmt.Errorf("the job template has no container %s", container)
		}
	}
	args, _ := target["args"].([]any)
	for _, a := range extra {
		args = append(args, a)
	}
	target["args"] = args
	return json.Marshal(spec)
}

// Going reports whether one of the CronJob's Jobs has not finished.
func (s *Starter) Going(ctx context.Context) (bool, error) {
	token, err := s.Token()
	if err != nil {
		return false, fmt.Errorf("reading the service account token: %w", err)
	}
	going, err := s.unfinished(ctx, token)
	return len(going) > 0, err
}

// Stop deletes each of the CronJob's unfinished Jobs with its pods, which stops the engine (it marks its
// run failed on the way out), and returns their names, or ErrNotRunning when none is going.
func (s *Starter) Stop(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	token, err := s.Token()
	if err != nil {
		return nil, fmt.Errorf("reading the service account token: %w", err)
	}
	going, err := s.unfinished(ctx, token)
	if err != nil {
		return nil, err
	}
	if len(going) == 0 {
		return nil, ErrNotRunning
	}
	for _, name := range going {
		u := s.API + "/apis/batch/v1/namespaces/" + s.Namespace + "/jobs/" + url.PathEscape(name) + "?propagationPolicy=Background"
		var status map[string]any
		if err := s.call(ctx, token, http.MethodDelete, u, nil, &status); err != nil {
			return nil, err
		}
	}
	return going, nil
}

// unfinished returns the names of the CronJob's Jobs that have not finished.
func (s *Starter) unfinished(ctx context.Context, token string) ([]string, error) {
	var jobs jobList
	if err := s.call(ctx, token, http.MethodGet, s.API+"/apis/batch/v1/namespaces/"+s.Namespace+"/jobs", nil, &jobs); err != nil {
		return nil, err
	}
	var names []string
	for _, j := range jobs.Items {
		if ownedBy(j.Metadata.OwnerReferences, s.CronJob) && !finished(j.Status.Conditions) {
			names = append(names, j.Metadata.Name)
		}
	}
	return names, nil
}

// call sends one request to the API server and decodes a 2xx answer into out.
func (s *Starter) call(ctx context.Context, token, method, target string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building a cluster request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, req.URL.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return fmt.Errorf("%s %s: the cluster answered %d", method, req.URL.Path, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out); err != nil {
		return fmt.Errorf("%s %s: reading the answer: %w", method, req.URL.Path, err)
	}
	return nil
}

// ownerRef is who owns a Job.
type ownerRef struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// condition is one of a Job's status conditions.
type condition struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

// ownedBy reports whether a CronJob of that name owns the Job.
func ownedBy(refs []ownerRef, cronJob string) bool {
	for _, r := range refs {
		if r.Kind == "CronJob" && r.Name == cronJob {
			return true
		}
	}
	return false
}

// finished reports whether a Job's conditions say it completed or failed.
func finished(conditions []condition) bool {
	for _, c := range conditions {
		if (c.Type == "Complete" || c.Type == "Failed") && c.Status == "True" {
			return true
		}
	}
	return false
}
