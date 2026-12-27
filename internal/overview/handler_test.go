package overview

import "testing"

func TestNewHandlerParsesReportTemplates(t *testing.T) {
	if _, err := NewHandler(nil, "../../web/templates"); err != nil {
		t.Fatalf("NewHandler() no pudo interpretar las plantillas: %v", err)
	}
}
