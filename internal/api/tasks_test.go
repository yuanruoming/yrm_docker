package api

import "testing"

func TestTaskManager(t *testing.T) {
	m := newTaskManager()
	a, ok := m.start("/docker/app", "")
	if !ok {
		t.Fatal("first task refused")
	}
	if _, ok := m.start("/docker/app", ""); ok {
		t.Error("second task for the same folder should be refused while the first runs")
	}
	if _, ok := m.start("/docker/other", ""); !ok {
		t.Error("a task for another folder should start")
	}

	if _, ok := m.start("/docker/lab", "", "web"); !ok {
		t.Error("stopping a service should start")
	}
	if _, ok := m.start("/docker/lab", "", "ticker"); !ok {
		t.Error("stopping another service at the same time should start")
	}
	if _, ok := m.start("/docker/lab", "", "web"); ok {
		t.Error("stopping the same service twice should be refused")
	}
	if _, ok := m.start("/docker/lab", ""); ok {
		t.Error("a project task should be refused while services are stopping")
	}
	if _, ok := m.start("/docker/app", "", "web"); ok {
		t.Error("stopping a service should be refused during a project task")
	}

	_, _ = a.Write([]byte("hello "))
	_, _ = a.Write([]byte("world"))
	out, done, _ := a.read(0)
	if string(out) != "hello world" || done {
		t.Errorf("read = %q, done = %v", out, done)
	}
	out, _, _ = a.read(6)
	if string(out) != "world" {
		t.Errorf("read from offset = %q", out)
	}

	a.finish()
	if _, done, _ := a.read(11); !done {
		t.Error("task should be done")
	}
	if _, ok := m.start("/docker/app", ""); !ok {
		t.Error("a new task should start once the previous one finished")
	}
	if m.get(a.ID) != a {
		t.Error("finished task should still be listed")
	}
}
