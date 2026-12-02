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

	for _, stage := range stages {
		in = stage(cancelable(in, done))
	}

	return cancelable(in, done)
}

func cancelable(in In, done In) Out {
	out := make(Bi)

	go func() {
		for {
			select {
			case <-done:
				close(out)
				drain(in)

				return
			case v, ok := <-in:
				if !ok {
					close(out)

					return
				}

				select {
				case <-done:
					close(out)
					drain(in)

					return
				case out <- v:
				}
			}
		}
	}()

	return out
}

func drain(in In) {
	for {
		if _, ok := <-in; !ok {
			return
		}
	}
}
