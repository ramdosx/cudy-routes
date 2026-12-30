package main

import (
	"reflect"
	"testing"
)

const germany = "DE_N_0000000000000001"
const german2 = "DE_N_0000000000000002"
const france = "FR_N_0000000000000003"

func TestQualityScope(t *testing.T) {
	t0 := int64(8000)
	allow := map[string]bool{germany: true, german2: true, france: true, "AUTO": true}
	h := history{}
	r := func(seconds int64) Reading {
		return Reading{At: t0 - seconds, TLS: 110, First: 250, Rate: 3200, OK: true}
	}
	d := Device{Choice: germany}
	target := func() string { return h.best(d, allow, t0, 0, r(2)) }
	for _, dt := range []int64{120, 62} {
		h.put(germany, Reading{At: t0 - dt})
	}
	for _, dt := range []int64{30, 8} {
		h.put(france, r(dt))
	}
	d.Auto = &AutoPlan{"smart", []string{"DE", "FR"}}
	if target() != "" {
		t.Fatal("premature")
	}
	h.put(germany, Reading{At: t0 - 4, First: 3600, Rate: 190, OK: true})
	if target() != france {
		t.Fatal("smart")
	}
	if h.best(d, allow, t0, 0, Reading{At: t0}) != "" || h.best(d, allow, t0, t0-900, r(1)) != "" {
		t.Fatal("uplink or cooldown")
	}
	d.Auto = nil
	if target() != "" {
		t.Fatal("manual")
	}
	d.Auto = &AutoPlan{"country", []string{"DE"}}
	if target() != "" {
		t.Fatal("wrong country")
	}
	h.put(german2, r(60))
	if target() != "" {
		t.Fatal("unconfirmed")
	}
	h.put(german2, r(15))
	if target() != german2 {
		t.Fatal("same country")
	}
	d.Direct = true
	if target() != "" || validAuto(d, allow) {
		t.Fatal("direct")
	}
	d.Direct = false
	for _, plan := range []AutoPlan{{"country", []string{"FR"}}, {"smart", nil}, {"smart", []string{"DE", "DE"}}, {"all", []string{"DE"}}, {"smart", []string{"DE", "x"}}} {
		d.Auto = &plan
		if validAuto(d, allow) {
			t.Fatal("invalid plan")
		}
	}
	if h.grade(germany, t0+1000).Count != 0 {
		t.Fatal("expiry")
	}
}
func TestScopedSelection(t *testing.T) {
	for _, fail := range []string{"OwnerVPN", "disk", "ok"} {
		state := map[string]string{"Owner": germany, "OwnerVPN": germany, "Travel": france, "Client_other": germany}
		apply := func(k, v string) bool { state[k] = v; return k != fail || v == germany }
		ok := selectDevice(choices(Device{Mac: "mine"}, "mine"), germany, german2, apply, func() bool { return fail != "disk" })
		expected := germany
		if fail == "ok" {
			expected = german2
		}
		if ok != (fail == "ok") || state["Owner"] != expected || state["OwnerVPN"] != expected || state["Travel"] != france || state["Client_other"] != germany {
			t.Fatal(state)
		}
	}
}
func TestAutomationNotRules(t *testing.T) {
	a := Device{IP: "192.168.200.11", Choice: germany, Categories: true}
	b := a
	b.Auto = &AutoPlan{"smart", []string{"DE", "FR"}}
	if !samePlan(a, b) || changeNeedsConfirm(a, b) {
		t.Fatal("changed routing")
	}
	var saved Device
	decode(encode(b), &saved)
	if !reflect.DeepEqual(b, saved) {
		t.Fatal("persistence")
	}
}
