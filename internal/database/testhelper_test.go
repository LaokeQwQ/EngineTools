package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

const engineDJSchema302 = `
CREATE TABLE Information (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	uuid TEXT,
	schemaVersionMajor INTEGER,
	schemaVersionMinor INTEGER,
	schemaVersionPatch INTEGER,
	currentPlayedIndiciator INTEGER,
	lastRekordBoxLibraryImportReadCounter INTEGER
);

CREATE TABLE Track (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	playOrder INTEGER,
	length INTEGER,
	bpm INTEGER,
	year INTEGER,
	path TEXT,
	filename TEXT,
	bitrate INTEGER,
	bpmAnalyzed REAL,
	albumArtId INTEGER,
	fileBytes INTEGER,
	title TEXT,
	artist TEXT,
	album TEXT,
	genre TEXT,
	comment TEXT,
	label TEXT,
	composer TEXT,
	remixer TEXT,
	key INTEGER,
	rating INTEGER,
	albumArt TEXT,
	timeLastPlayed TEXT,
	isPlayed BOOLEAN,
	fileType TEXT,
	isAnalyzed BOOLEAN,
	dateCreated TEXT,
	dateAdded TEXT,
	isAvailable BOOLEAN,
	isMetadataOfPackedTrackChanged BOOLEAN,
	isPerfomanceDataOfPackedTrackChanged BOOLEAN,
	playedIndicator INTEGER,
	isMetadataImported BOOLEAN,
	pdbImportKey INTEGER,
	streamingSource TEXT,
	uri TEXT,
	isBeatGridLocked BOOLEAN,
	originDatabaseUuid TEXT,
	originTrackId INTEGER,
	trackData BLOB,
	overviewWaveFormData BLOB,
	beatData BLOB,
	quickCues BLOB,
	loops BLOB,
	thirdPartySourceId INTEGER,
	streamingFlags INTEGER,
	explicitLyrics BOOLEAN
);

CREATE TABLE PerformanceData (
	trackId INTEGER PRIMARY KEY,
	trackData BLOB,
	FOREIGN KEY (trackId) REFERENCES Track(id) ON DELETE CASCADE
);

CREATE TABLE PreparelistEntity (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	trackId INTEGER,
	trackNumber INTEGER,
	FOREIGN KEY (trackId) REFERENCES Track(id) ON DELETE CASCADE
);

CREATE TABLE Playlist (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT,
	parentListId INTEGER,
	isPersisted BOOLEAN,
	nextListId INTEGER,
	lastEditTime DATETIME,
	isExplicitlyExported BOOLEAN
);

CREATE TABLE PlaylistEntity (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	listId INTEGER,
	trackId INTEGER,
	databaseUuid TEXT,
	nextEntityId INTEGER,
	membershipReference INTEGER,
	UNIQUE (listId, databaseUuid, trackId),
	FOREIGN KEY (listId) REFERENCES Playlist (id) ON DELETE CASCADE
);

CREATE TRIGGER trigger_before_delete_PlaylistEntity
BEFORE DELETE ON PlaylistEntity
WHEN OLD.trackId > 0
BEGIN
	UPDATE PlaylistEntity SET nextEntityId = OLD.nextEntityId WHERE nextEntityId = OLD.id;
END;
`

func createEngineDBAt(t *testing.T, dbPath, dbUUID string, schemaMajor int) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(dbPath), err)
	}
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rwc&_foreign_keys=on"))
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if _, err := db.Exec(engineDJSchema302); err != nil {
		_ = db.Close()
		t.Fatalf("create schema: %v", err)
	}
	if _, err := db.Exec(`
		INSERT INTO Information (uuid, schemaVersionMajor, schemaVersionMinor, schemaVersionPatch, currentPlayedIndiciator, lastRekordBoxLibraryImportReadCounter)
		VALUES (?, ?, 0, 2, 0, 0)
	`, dbUUID, schemaMajor); err != nil {
		_ = db.Close()
		t.Fatalf("insert Information: %v", err)
	}
	return db
}

func createTestEngineDB(t *testing.T, dbUUID string) string {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "Engine Library", "Database2", "m.db")
	db := createEngineDBAt(t, dbPath, dbUUID, 3)
	if err := db.Close(); err != nil {
		t.Fatalf("close test db: %v", err)
	}
	return dbPath
}

func createV1EnginePrimeDB(t *testing.T, dbPath string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		t.Fatalf("mkdir v1 dir: %v", err)
	}
	db, err := sql.Open("sqlite3", sqliteURI(dbPath, "mode=rwc"))
	if err != nil {
		t.Fatalf("open v1 db: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		CREATE TABLE Information (
			id INTEGER PRIMARY KEY,
			uuid TEXT,
			schemaVersionMajor INTEGER,
			schemaVersionMinor INTEGER,
			schemaVersionPatch INTEGER
		);
		INSERT INTO Information (id, uuid, schemaVersionMajor, schemaVersionMinor, schemaVersionPatch)
		VALUES (1, 'v1-uuid', 1, 18, 0);
	`); err != nil {
		t.Fatalf("create v1 schema: %v", err)
	}
}

func withTempBackupDir(t *testing.T, dir string) {
	t.Helper()
	orig := backupDirFunc
	backupDirFunc = func() (string, error) {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", err
		}
		return dir, nil
	}
	t.Cleanup(func() {
		backupDirFunc = orig
	})
}
