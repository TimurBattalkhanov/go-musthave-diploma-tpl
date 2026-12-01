package repository

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/TimurBattalkhanov/go-musthave-diploma-tpl/internal/models"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
)

func newMockStorage(t *testing.T) (*DBStorage, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &DBStorage{db: db}, mock
}

func TestRegisterUser(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name     string
		storeErr error
		wantErr  error
	}{
		{"success", nil, nil},
		{"login already exists", &pgconn.PgError{Code: pgerrcode.UniqueViolation}, ErrLoginTaken},
		{"db error", errStore, errStore},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			exec := mock.ExpectExec("INSERT INTO users").
				WithArgs("login", "password")
			if tt.storeErr != nil {
				exec.WillReturnError(tt.storeErr)
			} else {
				exec.WillReturnResult(sqlmock.NewResult(1, 1))
			}

			err := store.RegisterUser(context.Background(), "login", "password")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("RegisterUser() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetPasswordHash(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name     string
		storeErr error
		wantErr  error
	}{
		{"success", nil, nil},
		{"login not found", sql.ErrNoRows, ErrUserNotFound},
		{"store error", errStore, errStore},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			exec := mock.ExpectQuery("SELECT password FROM users").
				WithArgs("login")

			if tt.storeErr != nil {
				exec.WillReturnError(tt.storeErr)
			} else {
				exec.WillReturnRows(sqlmock.NewRows([]string{"password"}).AddRow("hash"))
			}

			hash, err := store.GetPasswordHash(context.Background(), "login")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetPasswordHash() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && hash != "hash" {
				t.Errorf("GetPasswordHash() hash = %v, want = %v", hash, "hash")
			}
		})
	}
}

func TestCreateOrder(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name         string
		insertErr    error
		insertedRows int64
		login        string
		selectErr    error
		wantErr      error
	}{
		{"new order", nil, 1, "", nil, nil},
		{"already created by the same user", nil, 0, "login", nil, ErrOrderIsAlreadyExists},
		{"created by another user", nil, 0, "other", nil, ErrOrderCreatedByAnotherUser},
		{"insert fails", errStore, 0, "", nil, errStore},
		{"owner lookup fails", nil, 0, "", errStore, errStore},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			insertMock := mock.ExpectExec("INSERT INTO orders").
				WithArgs("login", "123456")
			if tt.insertErr != nil {
				insertMock.WillReturnError(tt.insertErr)
			} else {
				insertMock.WillReturnResult(sqlmock.NewResult(1, tt.insertedRows))
			}

			if tt.insertErr == nil && tt.insertedRows == 0 {
				selectMock := mock.ExpectQuery("SELECT login FROM orders").
					WithArgs("123456")
				if tt.selectErr != nil {
					selectMock.WillReturnError(tt.selectErr)
				} else {
					selectMock.WillReturnRows(sqlmock.NewRows([]string{"login"}).AddRow(tt.login))
				}
			}

			err := store.CreateOrder(context.Background(), "login", "123456")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("CreateOrder() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetOrdersByLogin(t *testing.T) {
	errStore := errors.New("store error")
	uploaded := time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		storeErr    error
		wantErr     error
		emptyResult bool
		want        []models.Order
	}{
		{"success", nil, nil, false, []models.Order{
			{Number: "123456", Status: "PROCESSED", Accrual: 10.5, UploadedAt: uploaded},
			{Number: "654321", Status: "NEW", UploadedAt: uploaded}},
		},
		{"orders not found", nil, nil, true, nil},
		{"store error", errStore, errStore, false, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			selectMock := mock.ExpectQuery("SELECT number, status, accrual, uploaded_at FROM orders").
				WithArgs("login")

			if tt.storeErr != nil {
				selectMock.WillReturnError(tt.storeErr)
			} else {
				var rows = sqlmock.NewRows([]string{"number", "status", "accrual", "uploaded_at"})
				if !tt.emptyResult {
					rows = sqlmock.NewRows([]string{"number", "status", "accrual", "uploaded_at"}).
						AddRow("123456", "PROCESSED", 10.5, uploaded).
						AddRow("654321", "NEW", nil, uploaded)
				}
				selectMock.WillReturnRows(rows)
			}

			got, err := store.GetOrdersByLogin(context.Background(), "login")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetOrdersByLogin() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetOrdersByLogin() got = %v, want = %v", got, tt.want)
			}
		})
	}
}

func TestGetBalance(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name        string
		storeErr    error
		wantErr     error
		want        models.Balance
		emptyResult bool
	}{
		{"success", nil, nil, models.Balance{Current: 10.5, Withdrawn: 9}, false},
		{"user not found", nil, ErrUserNotFound, models.Balance{}, true},
		{"store error", errStore, errStore, models.Balance{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			selectMock := mock.ExpectQuery("SELECT balance, withdrawn FROM users").
				WithArgs("login")
			if tt.storeErr != nil {
				selectMock.WillReturnError(tt.storeErr)
			} else {
				var rows = sqlmock.NewRows([]string{"balance", "withdrawn"})
				if !tt.emptyResult {
					rows = sqlmock.NewRows([]string{"balance", "withdrawn"}).
						AddRow(10.5, 9)
				}
				selectMock.WillReturnRows(rows)
			}

			got, err := store.GetBalance(context.Background(), "login")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetBalance() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetBalance() got = %v, want = %v", got, tt.want)
			}
		})
	}
}

func TestWithdraw(t *testing.T) {
	errStore := errors.New("store error")
	processed := time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		updateErr   error
		updatedRows int64
		insertErr   error
		wantErr     error
	}{
		{"success", nil, 1, nil, nil},
		{"insufficient funds", nil, 0, nil, ErrInsufficientFunds},
		{"update error", errStore, 0, nil, errStore},
		{"insert error", nil, 1, errStore, errStore},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)

			mock.ExpectBegin()
			updateMock := mock.ExpectExec("UPDATE users").
				WithArgs(10.5, "login")
			if tt.updateErr != nil {
				updateMock.WillReturnError(tt.updateErr)
			} else {
				updateMock.WillReturnResult(sqlmock.NewResult(1, tt.updatedRows))
			}

			isInserted := tt.updateErr == nil && tt.updatedRows == 1
			if isInserted {
				insertMock := mock.ExpectExec("INSERT INTO withdrawals").
					WithArgs("123456", "login", 10.5)
				if tt.insertErr != nil {
					insertMock.WillReturnError(tt.insertErr)
				} else {
					insertMock.WillReturnResult(sqlmock.NewResult(1, 1))
				}
			}

			if tt.wantErr == nil {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			req := models.Withdraw{OrderID: "123456", Sum: 10.5, ProcessedAt: processed}
			err := store.Withdraw(context.Background(), "login", req)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Withdraw() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetWithdrawHistory(t *testing.T) {
	errStore := errors.New("store error")
	processed := time.Date(2026, time.November, 29, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		storeErr    error
		wantErr     error
		emptyResult bool
		want        []models.Withdraw
	}{
		{"success", nil, nil, false, []models.Withdraw{
			{OrderID: "123456", Sum: 10.5, ProcessedAt: processed},
			{OrderID: "654321", Sum: 0, ProcessedAt: processed}},
		},
		{"withdrawals not found", nil, nil, true, nil},
		{"store error", errStore, errStore, false, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			selectMock := mock.ExpectQuery("SELECT order_number, sum, processed_at FROM withdrawals").
				WithArgs("login")

			if tt.storeErr != nil {
				selectMock.WillReturnError(tt.storeErr)
			} else {
				var rows = sqlmock.NewRows([]string{"order", "sum", "processed_at"})
				if !tt.emptyResult {
					rows = sqlmock.NewRows([]string{"order", "sum", "processed_at"}).
						AddRow("123456", 10.5, processed).
						AddRow("654321", 0, processed)
				}
				selectMock.WillReturnRows(rows)
			}

			got, err := store.GetWithdrawHistory(context.Background(), "login")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetWithdrawHistory() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetWithdrawHistory() got = %v, want = %v", got, tt.want)
			}
		})
	}
}

func TestUpdateOrderStatusAndBalance(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name            string
		ordersErr       error
		isLoginReturned bool
		usersErr        error
		wantErr         error
		wantCommit      bool
	}{
		{"success", nil, true, nil, nil, true},
		{"order already finalized", nil, false, nil, nil, false},
		{"update orders error", errStore, false, nil, errStore, false},
		{"update users error", nil, true, errStore, errStore, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)

			mock.ExpectBegin()
			ordersMock := mock.ExpectQuery("UPDATE orders").
				WithArgs("PROCESSED", 10.5, "123456")
			if tt.ordersErr != nil {
				ordersMock.WillReturnError(tt.ordersErr)
			} else if tt.isLoginReturned {
				ordersMock.WillReturnRows(sqlmock.NewRows([]string{"login"}).AddRow("login"))
			} else {
				ordersMock.WillReturnRows(sqlmock.NewRows([]string{"login"}))
			}

			if tt.ordersErr == nil && tt.isLoginReturned {
				usersMock := mock.ExpectExec("UPDATE users").
					WithArgs(10.5, "login")
				if tt.usersErr != nil {
					usersMock.WillReturnError(tt.usersErr)
				} else {
					usersMock.WillReturnResult(sqlmock.NewResult(1, 1))
				}
			}

			if tt.wantCommit {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			err := store.UpdateOrderStatusAndBalance(context.Background(), "123456", "PROCESSED", 10.5)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("UpdateOrderStatusAndBalance() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdateOrderStatus(t *testing.T) {
	errStore := errors.New("store error")
	tests := []struct {
		name        string
		storeErr    error
		wantErr     error
		wantUpdated bool
	}{
		{"success", nil, nil, true},
		{"no updates any single row", nil, nil, false},
		{"store error", errStore, errStore, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)

			updateMock := mock.ExpectExec("UPDATE orders").
				WithArgs("INVALID", "123456")
			if tt.storeErr != nil {
				updateMock.WillReturnError(tt.storeErr)
			} else if tt.wantUpdated {
				updateMock.WillReturnResult(sqlmock.NewResult(1, 1))
			} else {
				updateMock.WillReturnResult(sqlmock.NewResult(0, 0))
			}

			err := store.UpdateOrderStatus(context.Background(), "123456", "INVALID")
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("UpdateOrderStatus() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestGetProcessingNumbers(t *testing.T) {
	errStore := errors.New("store error")

	tests := []struct {
		name        string
		storeErr    error
		wantErr     error
		emptyResult bool
		want        []string
	}{
		{"success", nil, nil, false, []string{"123456", "654321"}},
		{"numbers not found", nil, nil, true, nil},
		{"store error", errStore, errStore, false, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, mock := newMockStorage(t)
			selectMock := mock.ExpectQuery(regexp.QuoteMeta("SELECT number FROM orders WHERE status IN ('NEW', 'PROCESSING')"))

			if tt.storeErr != nil {
				selectMock.WillReturnError(tt.storeErr)
			} else {
				var rows = sqlmock.NewRows([]string{"number"})
				if !tt.emptyResult {
					rows = sqlmock.NewRows([]string{"number"}).
						AddRow("123456").
						AddRow("654321")
				}
				selectMock.WillReturnRows(rows)
			}

			got, err := store.GetProcessingNumbers(context.Background())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("GetProcessingNumbers() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("GetProcessingNumbers() got = %v, want = %v", got, tt.want)
			}
		})
	}
}
