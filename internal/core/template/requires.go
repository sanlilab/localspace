package template

import "strconv"

// checkRequires checks the requirements of s: each is one bin, lib or check, with a version that makes sense.
func (c *checker) checkRequires(at func(...string) []string, s Service) {
	for i, r := range s.Requires {
		if problem := r.Problem(); problem != "" {
			c.addf(at("requires", strconv.Itoa(i)), "%s", problem)
		}
	}
}
