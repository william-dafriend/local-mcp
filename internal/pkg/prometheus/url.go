package prometheus

import "fmt"

func Url(port int) string {
	return fmt.Sprintf("http://0.0.0.0:%v", port)
}
