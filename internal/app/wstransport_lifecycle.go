package app

import (
	"context"
	"errors"
)

func (t *wailsWSTransport) Stop() error {
	t.stopOnce.Do(func() {
		t.mu.Lock()
		t.stopping = true
		clients := make([]*wailsWSClient, 0, len(t.clients))
		for _, client := range t.clients {
			clients = append(clients, client)
		}
		server := t.server
		serveDone := t.serveDone
		t.mu.Unlock()
		for _, client := range clients {
			client.close()
			if client.conn != nil {
				_ = client.conn.CloseNow()
			}
		}
		if server != nil {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), wsShutdownTimeout)
			shutdownErr := server.Shutdown(shutdownCtx)
			cancel()
			var closeErr error
			if shutdownErr != nil {
				closeErr = server.Close()
			}
			t.stopErr = errors.Join(shutdownErr, closeErr)
		}
		t.clientsWG.Wait()
		if serveDone != nil {
			<-serveDone
		}
	})
	return t.stopErr
}

func (t *wailsWSTransport) addClient(client *wailsWSClient) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.stopping || t.clients == nil {
		return false
	}
	t.clients[client.conn] = client
	t.clientsWG.Add(1)
	if t.logger != nil {
		t.logger.Info("ws transport client connected", "clients", len(t.clients))
	}
	return true
}

func (t *wailsWSTransport) removeClient(client *wailsWSClient) {
	t.mu.Lock()
	delete(t.clients, client.conn)
	client.close()
	t.mu.Unlock()
	if t.logger != nil {
		t.logger.Info("ws transport client disconnected", "clients", len(t.clients))
	}
}

func (t *wailsWSTransport) finishClient(client *wailsWSClient) {
	t.removeClient(client)
	t.clientsWG.Done()
}

// clientCount returns the number of connected frontends (test helper).
func (t *wailsWSTransport) clientCount() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.clients)
}
