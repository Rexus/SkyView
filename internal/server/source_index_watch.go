package server

type sourceIndexWatcher interface {
	sync(project *Server, directories []string)
	close()
}
