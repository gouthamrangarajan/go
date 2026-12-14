package services

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	"datastar-grocery/models"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
	"golang.org/x/exp/slices"
)

type DBService struct {
	dbPool *sql.DB
}

func NewDBService() *DBService {
	dbUrl := os.Getenv("TURSO_DATABASE_URL")
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	url := fmt.Sprintf("%v?authToken=%v", dbUrl, authToken)

	dbPool, err := sql.Open("libsql", url)
	if err != nil {
		log.Fatalf("Critical: Could not open DB connection: %v", err)
	}

	// Verify the connection is actually working
	err = dbPool.Ping()
	if err != nil {
		log.Fatalf("Critical: Could not connect to Turso (Ping failed): %v", err)
	}

	dbPool.SetMaxOpenConns(25)
	dbPool.SetMaxIdleConns(10)

	return &DBService{dbPool: dbPool}
}

func (d *DBService) GetGroceryList(sort string) []models.Grocery {
	sort = strings.Trim(strings.ToUpper(sort), "")
	if !slices.Contains([]string{"ASC", "DESC"}, sort) {
		sort = " ORDER BY id DESC"
	} else {
		sort = fmt.Sprintf(" ORDER BY description COLLATE NOCASE %v", sort)
	}

	var data []models.Grocery = []models.Grocery{}
	query := "SELECT id,description,quantity,completed FROM grocery WHERE active = true" + sort
	rows, err := d.dbPool.Query(query)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to execute query: %v\n", err)
		return data
	}
	defer rows.Close()

	for rows.Next() {
		var item models.Grocery

		if err := rows.Scan(&item.Id, &item.Description, &item.Quantity, &item.Completed); err != nil {
			fmt.Println("Error scanning row:", err)
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Println("Error during rows iteration:", err)
	}
	return data
}

func (d *DBService) GetGroceryListViaChannel(sort string, channel chan<- []models.Grocery) {
	defer close(channel)
	channel <- d.GetGroceryList(sort)
}

func (d *DBService) GetGroceryListItem(dbUrl string, authToken string, id int) models.Grocery {
	var data models.Grocery = models.Grocery{}
	rows, err := d.dbPool.Query("SELECT id,description,quantity,completed FROM grocery WHERE active = true AND id = ?", id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to execute query: %v\n", err)
		return data
	}
	defer rows.Close()

	for rows.Next() {
		var item models.Grocery

		if err := rows.Scan(&item.Id, &item.Description, &item.Quantity, &item.Completed); err != nil {
			fmt.Println("Error scanning row:", err)
		} else {
			data = item
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Println("Error during rows iteration:", err)
	}
	return data
}

func (d *DBService) GetGroceryListItemViaChannel(databaseUrl string, authToken string, id int, channel chan<- models.Grocery) {
	defer close(channel)
	channel <- d.GetGroceryListItem(databaseUrl, authToken, id)
}

func (d *DBService) InsertGroceryItem(dbUrl string, authToken string, description string, quantity int) int {
	result, err := d.dbPool.Exec("INSERT INTO grocery (description, quantity) VALUES (?, ?)", description, quantity)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to execute query: %v\n", err)
		return 0
	}
	newId, errInsertId := result.LastInsertId()
	if errInsertId != nil {
		fmt.Fprintf(os.Stderr, "Error getting last inserted id: %v\n", errInsertId)
		return 0
	}
	return int(newId)
}

func (d *DBService) InsertGroceryItemViaChannel(databaseUrl string, authToken string, name string, quantity int, channel chan<- int) {
	defer close(channel)
	channel <- d.InsertGroceryItem(databaseUrl, authToken, name, quantity)
}

func (d *DBService) DeleteGroceryItem(dbUrl string, authToken string, id int) int {
	result, err := d.dbPool.Exec("UPDATE grocery SET active = false WHERE id = ?", id)
	// result, err := db.Exec("DELETE FROM grocery WHERE id = ?", id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to execute query: %v\n", err)
		return 0
	}
	rowsAffected, errDelete := result.RowsAffected()
	if errDelete != nil {
		fmt.Fprintf(os.Stderr, "Failed to get rows affected: %v\n", err)
		return 0
	}
	return int(rowsAffected)
}

func (d *DBService) DeleteGroceryItemViaChannel(databaseUrl string, authToken string, id int, channel chan<- int) {
	defer close(channel)
	channel <- d.DeleteGroceryItem(databaseUrl, authToken, id)
}

func (d *DBService) UpdateQuantityGroceryItem(dbUrl string, authToken string, id int, quantity int) int {
	result, err := d.dbPool.Exec("UPDATE grocery SET quantity = ? WHERE id = ?", quantity, id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to execute query: %v\n", err)
		return 0
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Fprintf(os.Stderr, "Failed to get rows affected: %v\n", err)
		return 0
	}
	return int(rowsAffected)
}

func (d *DBService) UpdateQuantityGroceryItemViaChannel(databaseUrl string, authToken string, id int, quantity int, channel chan<- int) {
	defer close(channel)
	channel <- d.UpdateQuantityGroceryItem(databaseUrl, authToken, id, quantity)
}

func (d *DBService) UpdateCompletedFieldGroceryItem(dbUrl string, authToken string, id int, completed bool) int {
	result, err := d.dbPool.Exec("UPDATE grocery SET completed = ? WHERE id = ?", completed, id)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to execute query: %v\n", err)
		return 0
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Fprintf(os.Stderr, "Failed to get rows affected: %v\n", err)
		return 0
	}
	return int(rowsAffected)
}

func (d *DBService) UpdateCompletedFieldGroceryItemViaChannel(databaseUrl string, authToken string, id int, completed bool, channel chan<- int) {
	defer close(channel)
	channel <- d.UpdateCompletedFieldGroceryItem(databaseUrl, authToken, id, completed)
}
