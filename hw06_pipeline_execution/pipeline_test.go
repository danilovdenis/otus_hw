package hw06pipelineexecution

import (
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	sleepPerStage = time.Millisecond * 100
	fault         = sleepPerStage / 2
)

func TestPipeline(t *testing.T) {
	// Stage generator
	g := func(_ string, f func(v interface{}) interface{}) Stage {
		return func(in In) Out {
			out := make(Bi)
			go func() {
				defer close(out)
				for v := range in {
					time.Sleep(sleepPerStage)
					out <- f(v)
				}
			}()
			return out
		}
	}

	stages := []Stage{
		g("Dummy", func(v interface{}) interface{} { return v }),
		g("Multiplier (* 2)", func(v interface{}) interface{} { return v.(int) * 2 }),
		g("Adder (+ 100)", func(v interface{}) interface{} { return v.(int) + 100 }),
		g("Stringifier", func(v interface{}) interface{} { return strconv.Itoa(v.(int)) }),
	}

	t.Run("simple case", func(t *testing.T) {
		in := make(Bi)
		data := []int{1, 2, 3, 4, 5}

		go func() {
			for _, v := range data {
				in <- v
			}
			close(in)
		}()

		result := make([]string, 0, 10)
		start := time.Now()
		for s := range ExecutePipeline(in, nil, stages...) {
			result = append(result, s.(string))
		}
		elapsed := time.Since(start)

		require.Equal(t, []string{"102", "104", "106", "108", "110"}, result)
		require.Less(t,
			int64(elapsed),
			// ~0.8s for processing 5 values in 4 stages (100ms every) concurrently
			int64(sleepPerStage)*int64(len(stages)+len(data)-1)+int64(fault))
	})

	t.Run("done case", func(t *testing.T) {
		in := make(Bi)
		done := make(Bi)
		data := []int{1, 2, 3, 4, 5}

		// Abort after 200ms
		abortDur := sleepPerStage * 2
		go func() {
			<-time.After(abortDur)
			close(done)
		}()

		go func() {
			for _, v := range data {
				in <- v
			}
			close(in)
		}()

		result := make([]string, 0, 10)
		start := time.Now()
		for s := range ExecutePipeline(in, done, stages...) {
			result = append(result, s.(string))
		}
		elapsed := time.Since(start)

		require.Len(t, result, 0)
		require.Less(t, int64(elapsed), int64(abortDur)+int64(fault))
	})
}

func TestAllStageStop(t *testing.T) {
	wg := sync.WaitGroup{}
	// Stage generator
	g := func(_ string, f func(v interface{}) interface{}) Stage {
		return func(in In) Out {
			out := make(Bi)
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer close(out)
				for v := range in {
					time.Sleep(sleepPerStage)
					out <- f(v)
				}
			}()
			return out
		}
	}

	stages := []Stage{
		g("Dummy", func(v interface{}) interface{} { return v }),
		g("Multiplier (* 2)", func(v interface{}) interface{} { return v.(int) * 2 }),
		g("Adder (+ 100)", func(v interface{}) interface{} { return v.(int) + 100 }),
		g("Stringifier", func(v interface{}) interface{} { return strconv.Itoa(v.(int)) }),
	}

	t.Run("done case", func(t *testing.T) {
		in := make(Bi)
		done := make(Bi)
		data := []int{1, 2, 3, 4, 5}

		// Abort after 200ms
		abortDur := sleepPerStage * 2
		go func() {
			<-time.After(abortDur)
			close(done)
		}()

		go func() {
			for _, v := range data {
				in <- v
			}
			close(in)
		}()

		result := make([]string, 0, 10)
		for s := range ExecutePipeline(in, done, stages...) {
			result = append(result, s.(string))
		}
		wg.Wait()

		require.Len(t, result, 0)
	})
}

func TestExecutePipelineNilInput(t *testing.T) {
	require.Nil(t, ExecutePipeline(nil, nil))
}

func TestExecutePipelineNoStages(t *testing.T) {
	in := make(Bi)

	go func() {
		defer close(in)

		for _, v := range []int{1, 2, 3} {
			in <- v
		}
	}()

	result := make([]int, 0, 3)
	for v := range ExecutePipeline(in, nil) {
		result = append(result, v.(int))
	}

	require.Equal(t, []int{1, 2, 3}, result)
}

func TestExecutePipelineCanceledBeforeStart(t *testing.T) {
	in := make(Bi)
	done := make(Bi)
	close(done)

	go func() {
		defer close(in)

		for i := 0; i < 5; i++ {
			in <- i
		}
	}()

	passThrough := func(in In) Out {
		return in
	}

	result := make([]int, 0, 5)
	for v := range ExecutePipeline(in, done, passThrough) {
		result = append(result, v.(int))
	}

	require.Empty(t, result)
}

// Bug 1: values can still leak to the output after done is already closed.
func TestReviewCancelBeforeStartLeaksValues(t *testing.T) {
	leaks := 0
	for i := 0; i < 2000; i++ {
		done := make(Bi)
		close(done)

		in := make(Bi) // nobody writes, closed at the end
		close(in)

		// Stage ignores its input and emits ready values into a buffered channel.
		stage := func(In) Out {
			out := make(Bi, 10)
			for j := 0; j < 10; j++ {
				out <- j
			}
			close(out)
			return out
		}

		got := 0
		for range ExecutePipeline(in, done, stage) {
			got++
		}
		if got > 0 {
			leaks++
		}
	}
	require.Zero(t, leaks, "output was non-empty in %d/2000 runs after done was closed before start", leaks)
}

// Bug 2a (deterministic): after done the pipeline keeps reading the source.
func TestReviewStillReadsSourceAfterCancel(t *testing.T) {
	in := make(Bi)
	done := make(Bi)

	out := ExecutePipeline(in, done)
	close(done)

	for v := range out {
		_ = v
	}

	// If cancellation really stopped the pipeline, nobody reads `in` anymore
	// and this send must block. In the current implementation the wrapper is
	// stuck in drain(in) and accepts the value.
	select {
	case in <- 1:
		t.Fatal("pipeline consumed a value from the source after cancellation")
	case <-time.After(100 * time.Millisecond):
	}
}

// Bug 2b: after cancellation the pipeline keeps draining a source that does not
// close, so its goroutines (and the producer) never stop.
func TestReviewCancelDoesNotStopWithOpenSource(t *testing.T) {
	in := make(Bi)
	done := make(Bi)

	var sent int64
	go func() {
		for {
			in <- 1
			atomic.AddInt64(&sent, 1)
		}
	}()

	out := ExecutePipeline(in, done)

	<-out // pipeline works before cancellation
	close(done)

	// Output must be closed promptly after cancellation.
	deadline := time.After(time.Second)
	for {
		select {
		case _, ok := <-out:
			if !ok {
				goto canceled
			}
		case <-deadline:
			t.Fatal("output was not closed after cancellation")
		}
	}
canceled:
	time.Sleep(50 * time.Millisecond)
	before := atomic.LoadInt64(&sent)
	time.Sleep(50 * time.Millisecond)
	after := atomic.LoadInt64(&sent)

	require.Equal(t, before, after,
		"pipeline still consumes the source after cancellation: %d -> %d values", before, after)
}

func passthroughStage(in In) Out {
	out := make(Bi)
	go func() {
		defer close(out)
		for v := range in {
			out <- v
		}
	}()
	return out
}

func TestNoValueDeliveredAfterDoneClosed(t *testing.T) {
	const runs = 100

	escaped, total := 0, 0
	for i := 0; i < runs; i++ {
		in := make(Bi)
		done := make(Bi)
		go func() {
			for j := 0; ; j++ { // infinite source: always a value in flight
				in <- j
			}
		}()

		out := ExecutePipeline(in, done, passthroughStage, passthroughStage, passthroughStage)

		var cancelled atomic.Bool
		go func() {
			time.Sleep(10 * time.Millisecond)
			close(done)
			cancelled.Store(true)
		}()

		for range out { // consumer reads continuously
			total++
			if cancelled.Load() {
				escaped++
			}
		}
	}

	t.Logf("%d values delivered after done was closed (of %d total, %d pipelines)",
		escaped, total, runs)
	require.Zero(t, escaped, "no value may leave the pipeline after cancel")
}
