package mysqlconn

import (
	"time"

	driver "github.com/go-sql-driver/mysql"
)

// Configure keeps matched-row counts and timestamp comparisons consistent across repositories.
func Configure(cfg *driver.Config) {
	cfg.ParseTime = true
	cfg.ClientFoundRows = true
	_ = cfg.Apply(driver.TimeTruncate(time.Millisecond))
	if cfg.Params == nil {
		cfg.Params = make(map[string]string)
	}
	cfg.Params["cte_max_recursion_depth"] = "10000"
	cfg.Params["transaction_isolation"] = "'READ-COMMITTED'"
}
