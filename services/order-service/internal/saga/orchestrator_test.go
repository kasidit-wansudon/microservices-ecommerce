package saga

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type step struct {
	name          string
	err, undoErr  error
	log           *[]string
	cancelRequest context.CancelFunc
}

func (s step) Name() string { return s.name }

func (s step) Execute(context.Context) error {
	if s.cancelRequest != nil {
		s.cancelRequest()
	}
	return s.err
}

func (s step) Compensate(ctx context.Context) error {
	*s.log = append(*s.log, s.name)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return s.undoErr
}

func TestCompensationRunsBackwardsAndDoesNotStopHalfWay(t *testing.T) {
	var undone []string
	ctx, cancel := context.WithCancel(context.Background())
	boom, stuck := errors.New("boom"), errors.New("stuck")

	result := NewSagaOrchestrator("test", []SagaStep{
		step{name: "a", log: &undone},
		step{name: "b", log: &undone, undoErr: stuck},
		step{name: "c", log: &undone, err: boom, cancelRequest: cancel},
		step{name: "d", log: &undone},
	}).Execute(ctx)

	if !reflect.DeepEqual(undone, []string{"b", "a"}) {
		t.Errorf("undone: %v", undone)
	}
	if result.Status != SagaStatusCompenseFail || result.FailedStep != "c" {
		t.Errorf("result: %+v", result)
	}
	if !errors.Is(result.Error, boom) || !errors.Is(result.Error, stuck) {
		t.Errorf("both errors must be reported: %v", result.Error)
	}
	if errors.Is(result.Error, context.Canceled) {
		t.Error("compensation must not depend on the request")
	}
}
