package docs

import "fmt"

var collectors []DataCollector

// Register adds a DataCollector to the global registry.
// Typically called in init() by each collector implementation.
func Register(c DataCollector) {
	for _, existing := range collectors {
		if existing.Name() == c.Name() {
			panic(fmt.Sprintf("docs: collector %q already registered", c.Name()))
		}
	}
	collectors = append(collectors, c)
}

// All returns all registered collectors.
func All() []DataCollector {
	result := make([]DataCollector, len(collectors))
	copy(result, collectors)
	return result
}

// ByName returns a collector by name, or nil if not found.
func ByName(name string) DataCollector {
	for _, c := range collectors {
		if c.Name() == name {
			return c
		}
	}
	return nil
}
