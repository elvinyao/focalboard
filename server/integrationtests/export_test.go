package integrationtests

import (
	"archive/zip"
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/utils"
	"github.com/stretchr/testify/require"
)

func importArchiveZip(t *testing.T, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("version.json")
	require.NoError(t, err)
	_, err = w.Write([]byte(version))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestImportArchiveAPIErrors(t *testing.T) {
	th := SetupTestHelper(t).InitBasic()
	defer th.TearDown()

	url := th.Client.GetTeamRoute(model.GlobalTeamID) + "/archive/import"
	r, err := th.Client.DoAPIPost(url, "not-a-multipart-body")
	require.Error(t, err)
	require.NotNil(t, r)
	defer r.Body.Close()
	require.Equal(t, http.StatusBadRequest, r.StatusCode)
	require.Equal(t, "application/json", r.Header.Get("Content-Type"))

	config := *th.Server.App().GetConfig()
	config.MaxFileSize = 1
	th.Server.App().SetConfig(&config)
	const version = `{"version":2}`
	resp := th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(importArchiveZip(t, version)))
	th.CheckRequestEntityTooLarge(resp)

	config.MaxFileSize = 4096
	archive := importArchiveZip(t, version+strings.Repeat(" ", 4096-len(version)))
	th.CheckOK(th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(archive)))
	archive = importArchiveZip(t, version+strings.Repeat(" ", 4097-len(version)))
	resp = th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(archive))
	th.CheckRequestEntityTooLarge(resp)
}

func TestImportArchiveLateOversizedAttachment(t *testing.T) {
	th := SetupTestHelper(t).InitBasic()
	defer th.TearDown()

	const limit = 8192
	config := *th.Server.App().GetConfig()
	config.MaxFileSize = limit
	th.Server.App().SetConfig(&config)

	archive := func(size int) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		add := func(name, data string) {
			w, err := zw.Create(name)
			require.NoError(t, err)
			_, err = w.Write([]byte(data))
			require.NoError(t, err)
		}
		add("version.json", `{"version":2}`)
		add("board/board.jsonl", `{"type":"board","data":{"id":"board","title":"Files","type":"O"}}
{"type":"block","data":{"id":"card","type":"card","boardId":"board","parentId":"board","title":"Test card"}}
{"type":"block","data":{"id":"first","type":"attachment","boardId":"board","parentId":"card","fields":{"fileId":"small.pdf"}}}
{"type":"block","data":{"id":"last","type":"attachment","boardId":"board","parentId":"card","fields":{"fileId":"large.pdf"}}}
`)
		add("board/small.pdf", "small")
		add("board/large.pdf", strings.Repeat("x", size))
		require.NoError(t, zw.Close())
		require.Less(t, buf.Len(), limit)
		return buf.Bytes()
	}
	boards := func() []*model.Board {
		result, err := th.Server.App().GetBoardsForUserAndTeam(th.GetUser1().ID, model.GlobalTeamID, true)
		require.NoError(t, err)
		return result
	}
	files := func() []string {
		result, err := filepath.Glob(filepath.Join(config.FilesPath, utils.GetBaseFilePath(), "*"))
		require.NoError(t, err)
		return result
	}
	beforeBoards, beforeFiles := boards(), files()
	th.CheckRequestEntityTooLarge(th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(archive(limit+1))))
	require.Equal(t, beforeFiles, files())
	require.Equal(t, beforeBoards, boards())

	th.CheckOK(th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(archive(limit))))
	require.Len(t, boards(), len(beforeBoards)+1)
	require.Len(t, files(), len(beforeFiles)+2)
}

func TestExportBoard(t *testing.T) {
	t.Run("export single board", func(t *testing.T) {
		th := SetupTestHelper(t).InitBasic()
		defer th.TearDown()

		board := &model.Board{
			ID:        utils.NewID(utils.IDTypeBoard),
			TeamID:    "test-team",
			Title:     "Export Test Board",
			CreatedBy: th.GetUser1().ID,
			Type:      model.BoardTypeOpen,
			CreateAt:  utils.GetMillis(),
			UpdateAt:  utils.GetMillis(),
		}

		block := &model.Block{
			ID:        utils.NewID(utils.IDTypeCard),
			ParentID:  board.ID,
			Type:      model.TypeCard,
			BoardID:   board.ID,
			Title:     "Test card # for export",
			CreatedBy: th.GetUser1().ID,
			CreateAt:  utils.GetMillis(),
			UpdateAt:  utils.GetMillis(),
		}

		babs := &model.BoardsAndBlocks{
			Boards: []*model.Board{board},
			Blocks: []*model.Block{block},
		}

		babs, resp := th.Client.CreateBoardsAndBlocks(babs)
		th.CheckOK(resp)

		// export the board to an in-memory archive file
		buf, resp := th.Client.ExportBoardArchive(babs.Boards[0].ID)
		th.CheckOK(resp)
		require.NotNil(t, buf)

		// import the archive file to team 0
		resp = th.Client.ImportArchive(model.GlobalTeamID, bytes.NewReader(buf))
		th.CheckOK(resp)
		require.NoError(t, resp.Error)

		// check for test card
		boardsImported, err := th.Server.App().GetBoardsForUserAndTeam(th.GetUser1().ID, model.GlobalTeamID, true)
		require.NoError(t, err)
		require.Len(t, boardsImported, 1)
		boardImported := boardsImported[0]
		blocksImported, err := th.Server.App().GetBlocksForBoard(boardImported.ID)
		require.NoError(t, err)
		require.Len(t, blocksImported, 1)
		require.Equal(t, block.Title, blocksImported[0].Title)
	})
}
