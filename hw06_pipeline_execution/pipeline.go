package hw06pipelineexecution

type (
	In  = <-chan interface{}
	Out = In
	Bi  = chan interface{}
)

type Stage func(in In) (out Out)

func ExecutePipeline(in In, done In, stages ...Stage) Out {
	if in == nil {
		return nil
	}

	in = cancelable(in, done, false)
	for _, stage := range stages {
		in = cancelable(stage(in), done, true)
	}

	return in
}

func cancelable(in In, done In, drainUpstream bool) Out {
	out := make(Bi)

	go func() {
		stop := func() {
			close(out)

			if drainUpstream {
				drainUntilClosed(in)
			}
		}

		for {
			select {
			case <-done:
				stop()

				return
			default:
			}

			select {
			case <-done:
				stop()

				return
			case v, ok := <-in:
				if !ok {
					close(out)

					return
				}

				select {
				case <-done:
					stop()

					return
				case out <- v:
				}
			}
		}
	}()

	return out
}

func drainUntilClosed(in In) {
	for {
		if _, ok := <-in; !ok {
			return
		}
	}
}
