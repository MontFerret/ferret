#ifdef NDEBUG
#error "Run this probe with assertions enabled"
#endif

#include <assert.h>
#include <stdio.h>
#include <string.h>
#include "sqlite3.h"

static sqlite3_stmt *prepare(sqlite3 *db, const char *sql) {
    sqlite3_stmt *stmt = NULL;
    assert(sqlite3_prepare_v2(db, sql, -1, &stmt, NULL) == SQLITE_OK);
    return stmt;
}

int main(void) {
    sqlite3 *db = NULL;
    assert(sqlite3_open(":memory:", &db) == SQLITE_OK);
    sqlite3_stmt *first = prepare(db, "SELECT 'one'");
    sqlite3_stmt *second = prepare(db, "SELECT 'two'");
    assert(sqlite3_step(first) == SQLITE_ROW);
    assert(sqlite3_step(second) == SQLITE_ROW);

    const unsigned char *row = sqlite3_column_text(first, 0);
    assert(row && sqlite3_column_bytes(first, 0) == 3);
    char copy[4];
    memcpy(copy, row, sizeof copy);
    assert(sqlite3_close(db) == SQLITE_BUSY);
    assert(sqlite3_finalize(first) == SQLITE_OK);
    assert(strcmp((const char *)sqlite3_column_text(second, 0), "two") == 0);
    assert(sqlite3_finalize(second) == SQLITE_OK);

    assert(sqlite3_exec(db, "create table t(i unique); insert into t values(1)",
                        NULL, NULL, NULL) == SQLITE_OK);
    sqlite3_stmt *duplicate = prepare(db, "insert into t values(1)");
    assert(sqlite3_step(duplicate) == SQLITE_CONSTRAINT);
    assert(sqlite3_finalize(duplicate) == SQLITE_CONSTRAINT);
    assert(sqlite3_close(db) == SQLITE_OK);
    assert(strcmp(copy, "one") == 0);
    printf("%s: busy with live children, sibling readable, copy=%s, constraint at finalize\n",
           sqlite3_libversion(), copy);
    return 0;
}
