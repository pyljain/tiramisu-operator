/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	_ "embed"

	arcv1alpha1 "github.com/pyljain/tiramisu-operator/api/v1alpha1"
	"github.com/redis/go-redis/v9"
)

const tiramisuFinalizer = "arc.tiramisu.citi.com/finalizer"

//go:embed allowedDomains.txt
var allAllowedDomains string

// TiramisuConfigReconciler reconciles a TiramisuConfig object
type TiramisuConfigReconciler struct {
	client.Client
	Scheme          *runtime.Scheme
	RedisConnection *redis.Client
}

// +kubebuilder:rbac:groups=arc.tiramisu.citi.com,resources=tiramisuconfigs,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=arc.tiramisu.citi.com,resources=tiramisuconfigs/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=arc.tiramisu.citi.com,resources=tiramisuconfigs/finalizers,verbs=update

// Reconcile is part of the main kubernetes reconciliation loop which aims to
// move the current state of the cluster closer to the desired state.
// TODO(user): Modify the Reconcile function to compare the state specified by
// the TiramisuConfig object against the actual cluster state, and then
// perform operations to make the cluster state reflect the state specified by
// the user.
//
// For more details, check Reconcile and its Result here:
// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.21.0/pkg/reconcile
func (r *TiramisuConfigReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx)
	configMapName := fmt.Sprintf("%s-cm", req.Namespace)
	tiramisuNamespace := "tiramisu"

	// Fetch config
	var cfg arcv1alpha1.TiramisuConfig
	err := r.Get(ctx, req.NamespacedName, &cfg)
	if err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	logger.Info("Reconciling TiramisuConfig")

	// Check if deletion is invoked
	if !cfg.ObjectMeta.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(&cfg, tiramisuFinalizer) {
			// Remove the corresponding configmap from the tiramisu namespace
			var configMap corev1.ConfigMap
			err = r.Get(ctx, client.ObjectKey{Namespace: tiramisuNamespace, Name: configMapName}, &configMap)
			if err == nil {
				err := r.Delete(ctx, &configMap)
				if err != nil {
					logger.Error(err, "Unable to delete configmap as part of cleanup")
					return ctrl.Result{}, err
				}
			}

			// Remove key from redis for agent
			cmd := r.RedisConnection.Del(ctx, req.Namespace)
			if cmd.Err() != nil {
				logger.Error(err, "Unable to delete Redis key as part of cleanup")
				return ctrl.Result{}, err
			}

			controllerutil.RemoveFinalizer(&cfg, tiramisuFinalizer)
			err = r.Update(ctx, &cfg)
			if err != nil {
				logger.Error(err, "Unable to update Tiramisu Config")
				return ctrl.Result{}, err
			}
		}

		return ctrl.Result{}, err
	}

	// Adding finalizer to support cleanup during deletion
	if !controllerutil.ContainsFinalizer(&cfg, tiramisuFinalizer) {
		logger.Info("Adding finalizer")
		controllerutil.AddFinalizer(&cfg, tiramisuFinalizer)
		err := r.Update(ctx, &cfg)
		if err != nil {
			logger.Error(err, "Could not create a finalizer")
			return ctrl.Result{}, err
		}
		logger.Info("Added finalizer")
		return ctrl.Result{
			RequeueAfter: 1 * time.Second,
		}, err
	}

	// Get list of allowed domains from the agent config.
	allowedDomains := cfg.Spec.AllowedDomains

	// Check if allowed domains are in the default list of all allowed domains.
	allDomainsList := strings.Split(allAllowedDomains, "\n")
	domainsToApply := []string{}

	cfg.Status.ProvisionedDomains = make(map[string]string)

	for _, rd := range allowedDomains {
		if !slices.Contains(allDomainsList, rd) {
			log.Printf("Requested domain %s isn't permitted", rd)
			cfg.Status.ProvisionedDomains[rd] = "Failed: Not Permitted"
			continue
		}

		cfg.Status.ProvisionedDomains[rd] = "Provisioned"
		domainsToApply = append(domainsToApply, rd)
	}

	// If one or more domain is missing, add the rest and create / update the config map with the allowed subset. Provide user error
	// for the rest.

	var configMap corev1.ConfigMap
	err = r.Get(ctx, client.ObjectKey{Namespace: tiramisuNamespace, Name: configMapName}, &configMap)
	if err != nil {
		// Create the config map
		configMap = corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      configMapName,
				Namespace: tiramisuNamespace,
			},
			Data: map[string]string{
				"allowedDomains": strings.Join(domainsToApply, "\n"),
			},
		}

		// if err := controllerutil.SetControllerReference(&cfg, &configMap, r.Scheme); err != nil {
		// 	return ctrl.Result{}, err
		// }

		err := r.Create(ctx, &configMap)
		if err != nil {
			logger.Error(err, "Failed to create config map")
			return ctrl.Result{}, err
		}
		return ctrl.Result{}, err

	} else {
		configMap.Data["allowedDomains"] = strings.Join(domainsToApply, "\n")
		err := r.Update(ctx, &configMap)
		if err != nil {
			logger.Error(err, "Failed to update config map")
			return ctrl.Result{}, err
		}
	}

	// Update the cache for the proxy namespace
	statusCmd := r.RedisConnection.Set(ctx, req.Namespace, strings.Join(domainsToApply, ","), -1)
	if statusCmd.Err() != nil {
		logger.Error(err, "Unable to update Redis")
		return ctrl.Result{}, statusCmd.Err()
	}

	// Update the status
	err = r.Status().Update(ctx, &cfg)
	if err != nil {
		logger.Error(err, "Failed to update status")
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager.
func (r *TiramisuConfigReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&arcv1alpha1.TiramisuConfig{}).
		Named("tiramisuconfig").
		Complete(r)
}
