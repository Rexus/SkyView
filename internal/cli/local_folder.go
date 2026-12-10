package cli

import (
	"flag"
	"fmt"
	"io"

	"github.com/Rexus/SkyView/internal/projects"
)

func runLocalFolder(args []string, out, errOut io.Writer) error {
	if !projects.NativeFolderApprovals {
		return fmt.Errorf("local folder authorization is disabled in this container build")
	}
	if len(args) == 0 || args[0] != "authorize" {
		return fmt.Errorf("usage: skyview local-folder authorize -workspace <workspace> -name <id> -directory <path>")
	}
	flags := flag.NewFlagSet("local-folder authorize", flag.ContinueOnError)
	flags.SetOutput(errOut)
	workspace := flags.String("workspace", "", "existing workspace used by the local SkyView instance")
	name := flags.String("name", "", "lowercase folder approval ID")
	directory := flags.String("directory", "", "project directory on this computer")
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	approval, err := projects.AuthorizeLocalFolder(*workspace, *name, *directory)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Approved %q at %s for workspace %s. Refresh locations in SkyView.\n", approval.Name, approval.Directory, *workspace)
	return err
}
