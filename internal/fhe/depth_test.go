package fhe

import (
	"testing"
)

func TestDepthLimitU07(t *testing.T) {
	profiles := loadTestProfiles(t)
	for _, tc := range []struct {
		name         string
		wantSuccessN int
	}{
		{"P1", 2},
		{"P2", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := mustParams(t, profiles[tc.name])
			rep, err := RunDepthExperiment(tc.name, params)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Rescaled) != tc.wantSuccessN+1 {
				t.Fatalf("%s rescaled steps = %d, want %d", tc.name, len(rep.Rescaled), tc.wantSuccessN+1)
			}
			for i := range tc.wantSuccessN {
				s := rep.Rescaled[i]
				if s.Err != "" || s.AbsErr >= 0.01 {
					t.Fatalf("%s step %d failed unexpectedly: %+v", tc.name, s.Step, s)
				}
			}
			last := rep.Rescaled[tc.wantSuccessN]
			if last.Err == "" && last.AbsErr <= 0.01 {
				t.Fatalf("%s final step should fail or exceed tolerance: %+v", tc.name, last)
			}
			if len(rep.Unrescaled) == 0 || rep.Unrescaled[len(rep.Unrescaled)-1].ScaleAfter <= params.DefaultScale().Log2() {
				t.Fatalf("%s unrescaled did not record scale growth: %+v", tc.name, rep.Unrescaled)
			}
			if tc.name == "P1" {
				lastBill := rep.BillPlusExtra[len(rep.BillPlusExtra)-1]
				if lastBill.Err == "" {
					t.Fatalf("P1 extra mult after bill succeeded unexpectedly: %+v", lastBill)
				}
			}
		})
	}
}
