package prometheus

import "fmt"

func Address(port int) string {
	return fmt.Sprintf("0.0.0.0:%v", port)
}
