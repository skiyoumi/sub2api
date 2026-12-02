package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
)

func newCyberChargeMockRepo(t *testing.T) (*userRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	drv := entsql.OpenDB(dialect.Postgres, db)
	client := dbent.NewClient(dbent.Driver(drv))
	t.Cleanup(func() { _ = client.Close() })
	return newUserRepositoryWithSQL(client, db), mock
}

func TestDeductCyberPolicyChargeSpendsBonusThenPermanentAndWritesLedger(t *testing.T) {
	repo, mock := newCyberChargeMockRepo(t)
	mock.ExpectBegin()
	mock.ExpectExec(`(?s)INSERT INTO cyber_policy_charge_records.*ON CONFLICT \(request_id\) DO NOTHING`).
		WithArgs(int64(7), int64(3), "", "cyber_policy:req-1", "0.5").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`(?s)SELECT balance::text FROM users`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"balance"}).AddRow("10"))
	mock.ExpectQuery(`(?s)SELECT id, remaining_amount::text, source_type, source_id, expires_at <= NOW\(\)`).
		WithArgs(int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "remaining_amount", "source_type", "source_id", "expired"}).
			AddRow(int64(11), "0.2", "recharge", "order-1", false))
	mock.ExpectExec(`(?s)UPDATE wallet_bonus_grants SET remaining_amount = remaining_amount - \$1`).
		WithArgs("0.2", int64(11)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)INSERT INTO wallet_bonus_transactions.*'SPEND'`).
		WithArgs(int64(7), int64(11), "0.2", "cyber_policy:req-1", "recharge", "order-1", "9.5").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectQuery(`(?s)UPDATE users SET balance = \$1.*RETURNING id`).
		WithArgs("9.5", int64(7)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectExec(`(?s)UPDATE cyber_policy_charge_records`).
		WithArgs("0.5", "0.2", "0.3", "9.5", "cyber_policy:req-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	got, err := repo.DeductCyberPolicyCharge(context.Background(), 7, 3, "", 0.5, "cyber_policy:req-1", 2*time.Minute)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, got.Charged)
	require.InDelta(t, 0.5, got.Amount, 1e-9)
	require.InDelta(t, 0.2, got.BonusSpent, 1e-9)
	require.InDelta(t, 0.3, got.PermanentSpent, 1e-9)
	require.InDelta(t, 9.5, got.NewBalance, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductCyberPolicyChargeReplaysLedgerWithoutSecondDeduction(t *testing.T) {
	repo, mock := newCyberChargeMockRepo(t)
	mock.ExpectBegin()
	mock.ExpectExec(`(?s)INSERT INTO cyber_policy_charge_records.*ON CONFLICT \(request_id\) DO NOTHING`).
		WithArgs(int64(7), int64(3), "", "cyber_policy:req-1", "0.5").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`(?s)SELECT charged_amount::text, bonus_spent::text, permanent_spent::text, balance_after::text`).
		WithArgs("cyber_policy:req-1").
		WillReturnRows(sqlmock.NewRows([]string{"charged_amount", "bonus_spent", "permanent_spent", "balance_after"}).
			AddRow("0.5", "0.2", "0.3", "9.5"))
	mock.ExpectRollback()

	got, err := repo.DeductCyberPolicyCharge(context.Background(), 7, 3, "", 0.5, "cyber_policy:req-1", 2*time.Minute)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, got.Charged)
	require.InDelta(t, 0.2, got.BonusSpent, 1e-9)
	require.InDelta(t, 0.3, got.PermanentSpent, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeductCyberPolicyChargeDedupesChargedSessionBeforeDeduction(t *testing.T) {
	repo, mock := newCyberChargeMockRepo(t)
	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_xact_lock(hashtext($1))")).
		WithArgs("cyber_policy_charge:7:3:session-1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`(?s)SELECT 1 FROM cyber_policy_charge_records.*charged_amount > 0`).
		WithArgs(int64(7), int64(3), "session-1", float64(120)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(1))
	mock.ExpectRollback()

	got, err := repo.DeductCyberPolicyCharge(context.Background(), 7, 3, "session-1", 0.5, "cyber_policy:req-2", 2*time.Minute)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.True(t, got.Deduped)
	require.False(t, got.Charged)
	require.Zero(t, got.Amount)
	require.NoError(t, mock.ExpectationsWereMet())
}
