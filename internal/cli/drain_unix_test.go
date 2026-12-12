//go:build unix

package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestNomadDrainVerifiesSessionMetadata(t *testing.T) {
	const (
		id     = "1207-155553"
		first  = "00000000-1111-2222-3333-444444444444"
		second = "44444444-3333-2222-1111-000000000000"
	)
	for _, tc := range []struct {
		name, firstSession, secondSession string
		alreadyDraining, wantPost         bool
		want                              string
	}{
		{"unique match", "other", id, false, true, second},
		{"missing match", "other", "other", false, false, ""},
		{"duplicate match", id, id, false, false, ""},
		{"repeat drain", "other", id, true, false, second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			client := &http.Client{Transport: nomadTestTransport(func(r *http.Request) (string, error) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v1/nodes":
					return fmt.Sprintf(`[{"ID":%q,"Status":"ready"},{"ID":%q,"Status":"ready"}]`, first, second), nil
				case "GET /v1/node/" + first:
					return fmt.Sprintf(`{"ID":%q,"Status":"ready","Meta":{"sortie_session_id":%q}}`, first, tc.firstSession), nil
				case "GET /v1/node/" + second:
					strategy := "null"
					if tc.alreadyDraining {
						strategy = "{}"
					}
					return fmt.Sprintf(`{"ID":%q,"Status":"ready","Meta":{"sortie_session_id":%q},"DrainStrategy":%s}`, second, tc.secondSession, strategy), nil
				case "POST /v1/node/" + second + "/drain":
					posts++
					var body struct {
						DrainSpec *struct {
							Deadline         int
							IgnoreSystemJobs bool
						}
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.DrainSpec == nil || body.DrainSpec.Deadline != 0 || body.DrainSpec.IgnoreSystemJobs {
						t.Fatalf("invalid graceful drain request: %+v, %v", body, err)
					}
					return "{}", nil
				}
				t.Fatalf("unexpected Nomad request %s %s", r.Method, r.URL.Path)
				return "", nil
			})}
			got, err := requestNomadDrain(t.Context(), client, id)
			if got != tc.want || (err == nil) != (tc.want != "") || (posts == 1) != tc.wantPost || posts > 1 {
				t.Fatalf("node %q, posts %d, error %v", got, posts, err)
			}
		})
	}
}
