package billing

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/testdata/mysqltest"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

func TestReserveUsageBalanceSerializesConcurrentMySQLRequests(t *testing.T) {
	db, err := mysqltest.Open(t)
	if err != nil {
		t.Fatalf("open mysql: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("resolve mysql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(8)
	defer sqlDB.Close()
	if err = db.AutoMigrate(&models.UsageLedger{}, &models.BillingAccount{}, &models.BalanceTransaction{}, &models.UsageReservation{}); err != nil {
		t.Fatalf("migrate billing tables: %v", err)
	}

	userID := uint(time.Now().UnixNano()%1_000_000_000) + 1
	if err = db.Create(&models.BillingAccount{UserID: userID, Currency: "USD", BalanceNanousd: 100, Status: "active"}).Error; err != nil {
		t.Fatalf("create billing account: %v", err)
	}
	defer func() {
		_ = db.Where("user_id = ?", userID).Delete(&models.UsageReservation{}).Error
		_ = db.Where("user_id = ?", userID).Delete(&models.BalanceTransaction{}).Error
		_ = db.Where("user_id = ?", userID).Delete(&models.BillingAccount{}).Error
	}()

	repo := NewRepo(db)
	start := make(chan struct{})
	requestCount := domainbilling.UsageReservationMaxActivePerUser + 1
	results := make(chan error, requestCount)
	var wg sync.WaitGroup
	for index := 0; index < requestCount; index++ {
		refNo := fmt.Sprintf("mysql_run_%d", index)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, reserveErr := repo.ReserveUsageBalance(context.Background(), domainbilling.UsageBalanceReservationRequest{
				UserID:           userID,
				RefNo:            refNo,
				Mode:             "usage",
				RequestedNanousd: 0,
			})
			results <- reserveErr
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	var successCount int
	var limitCount int
	for reserveErr := range results {
		switch {
		case reserveErr == nil:
			successCount++
		case errors.Is(reserveErr, repository.ErrUsageReservationLimitExceeded):
			limitCount++
		default:
			t.Fatalf("concurrent reserve error = %v", reserveErr)
		}
	}
	if successCount != domainbilling.UsageReservationMaxActivePerUser || limitCount != 1 {
		t.Fatalf("concurrent reserve results = success %d, limited %d; want %d/1", successCount, limitCount, domainbilling.UsageReservationMaxActivePerUser)
	}
}
