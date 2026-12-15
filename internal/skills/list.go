package skills

import (
	"fmt"
	"io"
	"net/http"
	"text/tabwriter"
)

// List prints the skills available in slug@branch.
func List(client *http.Client, slug, branch string, w io.Writer) error {
	tgz, cleanup, err := Download(client, slug, branch)
	if err != nil {
		return err
	}
	defer cleanup()
	return listFromTarball(tgz, w)
}

func listFromTarball(tgzPath string, w io.Writer) error {
	metas, err := ReadMeta(tgzPath)
	if err != nil {
		return err
	}
	if len(metas) == 0 {
		_, err = fmt.Fprintln(w, "no skills")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, m := range metas {
		fmt.Fprintf(tw, "  %s\t%s\n", m.Name, m.Description)
	}
	return tw.Flush()
}
