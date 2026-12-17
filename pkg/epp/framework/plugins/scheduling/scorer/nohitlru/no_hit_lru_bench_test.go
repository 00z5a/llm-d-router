/*
Copyright 2026 The llm-d Authors.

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

package nohitlru_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	k8stypes "k8s.io/apimachinery/pkg/types"

	fwkdl "github.com/llm-d/llm-d-router/pkg/epp/framework/interface/datalayer"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/interface/scheduling"
	"github.com/llm-d/llm-d-router/pkg/epp/framework/plugins/scheduling/scorer/nohitlru"
)

// BenchmarkScoreColdRequest scores a cold request over endpoints that have all
// served cold requests before, in a shuffled order. The names have the length
// of Deployment pod names.
func BenchmarkScoreColdRequest(b *testing.B) {
	for _, pods := range []int{50, 200} {
		b.Run(fmt.Sprintf("pods_%d", pods), func(b *testing.B) {
			ctx := b.Context()
			scorer := nohitlru.NewNoHitLRU(ctx, nohitlru.NoHitLRUType, &nohitlru.Parameters{LRUSize: 1024})
			endpoints := make([]scheduling.Endpoint, pods)
			for i := range endpoints {
				endpoints[i] = scheduling.NewEndpoint(&fwkdl.EndpointMetadata{
					ID: k8stypes.NamespacedName{Namespace: "llm-d-inference", Name: fmt.Sprintf("qwen3-32b-decode-6f9c7b8d5d-%05d", i)},
				}, nil, nil)
			}
			order := rand.New(rand.NewPCG(1, 2)).Perm(pods)
			for n, i := range order {
				req := &scheduling.InferenceRequest{RequestID: fmt.Sprintf("seed-%d", n)}
				scorer.Score(ctx, req, endpoints)
				result := &scheduling.SchedulingResult{
					PrimaryProfileName: "default",
					ProfileResults: map[string]*scheduling.ProfileRunResult{
						"default": {TargetEndpoints: []scheduling.Endpoint{endpoints[i]}},
					},
				}
				if err := scorer.PreRequest(ctx, req, result); err != nil {
					b.Fatal(err)
				}
			}
			req := &scheduling.InferenceRequest{RequestID: "bench"}
			scores := scorer.Score(ctx, req, endpoints)
			if len(scores) != pods {
				b.Fatalf("scored %d endpoints, want %d", len(scores), pods)
			}
			// The first endpoint seeded is the least recently used one.
			if got := scores[endpoints[order[0]]]; got != 1 {
				b.Fatalf("least recently used endpoint scored %v, want 1", got)
			}
			b.ReportAllocs()
			for b.Loop() {
				scorer.Score(ctx, req, endpoints)
			}
		})
	}
}
