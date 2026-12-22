package httpapi

import (
	"net/http"
	"time"
)

func (a *api) downloadMembers(w http.ResponseWriter, r *http.Request) error {
	if err := allowLongTransfer(w); err != nil {
		return err
	}
	key := r.PathValue("key")
	file, err := a.groups.Download(r.Context(), key, actor(r))
	if err != nil {
		return err
	}
	defer file.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+key+`.txt"`)
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, file)
	return nil
}
