package main

import (
	"os"
	"path/filepath"
	"strings"
)

// The demo reviews two features in a fictional order service.
var demoFiles = []struct{ path, before, after string }{
	{path: "src/cancel_service.py", before: `from repository import delete_order


def cancel_order(order_id):
    return delete_order(order_id)
`, after: `from repository import update_status


def cancel_order(order_id, user_id):
    return update_status(order_id, "cancelled", user_id)
`},
	{path: "src/order_controller.py", before: `from order_service import place_order
from cancel_service import cancel_order
from permissions import require_owner


def create(request):
    return place_order(request.items)


def cancel(request):
    return cancel_order(request.order_id)
`, after: `from order_service import place_order
from cancel_service import cancel_order
from permissions import require_owner


def authorize(request):
    return require_owner(request)


def create(request):
    user_id = authorize(request)
    return place_order(request.items, user_id)


def cancel(request):
    user_id = authorize(request)
    return cancel_order(request.order_id, user_id)
`},
	{path: "src/order_service.py", before: `from repository import save_order


def place_order(items):
    order = {"items": items, "status": "pending"}
    return save_order(order)
`, after: `from repository import save_order


def place_order(items, user_id):
    if not items:
        raise ValueError("Empty order")
    order = {"items": items, "status": "pending", "owner": user_id}
    return save_order(order)
`},
	{path: "src/repository.py", before: `def save_order(order):
    return order


def delete_order(order_id):
    return {"deleted": order_id}
`, after: `def save_order(order):
    return order


def update_status(order_id, status, user_id):
    # Demo stub: a real database must enforce owner and status atomically.
    return {"id": order_id, "status": status, "owner": user_id}
`},
	{path: "src/permissions.py", before: `def require_owner(request):
    if not request.is_owner:
        raise PermissionError("Order access denied")
    return request.user_id
`},
}

func demoReview() (*review, error) {
	dir, err := os.MkdirTemp("", "reviewgraph-demo-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	repo := repository{
		dir: dir,
		env: append(os.Environ(),
			"GIT_AUTHOR_NAME=ReviewGraph Demo", "GIT_COMMITTER_NAME=ReviewGraph Demo",
			"GIT_AUTHOR_EMAIL=demo@example.invalid", "GIT_COMMITTER_EMAIL=demo@example.invalid",
			"GIT_AUTHOR_DATE=2025-01-01T00:00:00Z", "GIT_COMMITTER_DATE=2025-01-01T00:00:00Z",
		),
	}
	if _, err := repo.git("init", "-q", "--object-format=sha1", "--template="); err != nil {
		return nil, err
	}
	for _, f := range demoFiles {
		if err := writePrivate(filepath.Join(dir, f.path), []byte(f.before)); err != nil {
			return nil, err
		}
	}
	if err := demoCommit(repo, "Initial demo"); err != nil {
		return nil, err
	}
	for _, f := range demoFiles {
		if f.after != "" {
			if err := writePrivate(filepath.Join(dir, f.path), []byte(f.after)); err != nil {
				return nil, err
			}
		}
	}
	if err := demoCommit(repo, "Order ownership and cancellation"); err != nil {
		return nil, err
	}
	r, err := capture(repo, "HEAD^", "HEAD")
	if err != nil {
		return nil, err
	}
	r.Demo = true
	if err := annotate(r, makeDemoAnnotations(r), repo.blob); err != nil {
		return nil, err
	}
	return r, nil
}

func demoCommit(repo repository, message string) error {
	if _, err := repo.git("-c", "core.autocrlf=false", "add", "--", "src"); err != nil {
		return err
	}
	_, err := repo.git("-c", "core.hooksPath="+filepath.Join(repo.dir, "no-hooks"),
		"-c", "commit.gpgsign=false", "commit", "-qm", message)
	return err
}

func makeDemoAnnotations(r *review) *annotations {
	const controller = "src/order_controller.py"
	const permissions = "src/permissions.py"
	const createService = "src/order_service.py"
	const cancelService = "src/cancel_service.py"
	const storage = "src/repository.py"
	a := &annotations{
		Snapshot: r.Snapshot,
		Features: []feature{
			{"create", "Create order", "Validate items and associate new orders with their owner."},
			{"cancel", "Cancel order", "Keep order history and enforce ownership when cancelling."},
		},
		ContextFiles: []string{permissions},
		Depths: map[string]int{
			fileID(controller): 1, fileID(permissions): 2, fileID(createService): 2,
			fileID(cancelService): 2, fileID(storage): 3,
		},
		Blocks:  make(map[string]blockAnnotation),
		Symbols: make(map[string][]symbol),
	}
	for _, f := range r.Files {
		block := demoBlock(f.Path)
		for _, h := range f.Hunks {
			a.Blocks[h.ID] = block
		}
	}
	for _, f := range demoFiles {
		source := f.after
		if source == "" {
			source = f.before
		}
		for i, row := range strings.Split(source, "\n") {
			if def, ok := strings.CutPrefix(row, "def "); ok {
				name, _, _ := strings.Cut(def, "(")
				a.Symbols[fileID(f.path)] = append(a.Symbols[fileID(f.path)], symbol{name, i + 1})
			}
		}
	}
	for _, flow := range []struct{ feature, service, call string }{
		{"create", createService, "create → place_order"},
		{"cancel", cancelService, "cancel → cancel_order"},
	} {
		a.Edges = append(a.Edges,
			edge{flow.feature, "req:" + flow.feature, fileID(controller), "Requirement entry point", "inferred"},
			edge{flow.feature, fileID(controller), fileID(permissions), "authorize → require_owner", "observed"},
			edge{flow.feature, fileID(controller), fileID(flow.service), flow.call, "observed"},
			edge{flow.feature, fileID(flow.service), fileID(storage), "Persistence call", "observed"},
		)
	}
	return a
}

func demoBlock(path string) blockAnnotation {
	switch path {
	case "src/order_controller.py":
		return blockAnnotation{
			Title:        "Require ownership at the order entry points",
			Requirements: []string{"create", "cancel"},
			Rationale: map[string]rationale{
				"create": {
					Intent:   "Creating an order now requires an ownership check. The controller resolves the owner before it calls the order service and passes that identity along with the order items. This keeps the ownership check at the entry point and gives the service the identity it needs to associate the saved order with the current user.",
					Evidence: "create() calls authorize(), which delegates to require_owner() in the unchanged permissions.py. The returned user ID is passed to place_order().",
				},
				"cancel": {
					Intent:      "Cancellation now goes through the same ownership check as creation. The controller forwards the resolved user to the cancellation service, letting the downstream update identify both the order and the user performing the action.",
					Evidence:    "cancel() calls authorize() before passing the order ID and user ID to cancel_order().",
					Uncertainty: "The demo storage layer is a stub. This path does not demonstrate a database-level ownership check.",
				},
			},
		}
	case "src/order_service.py":
		return blockAnnotation{
			Title:        "Validate and store a new order",
			Requirements: []string{"create"},
			Rationale: map[string]rationale{"create": {
				Intent:   "The service rejects an empty item list before creating a pending order. It also stores the user ID supplied by the controller as the order owner, so the saved data carries the identity resolved at the entry point.",
				Evidence: "place_order() raises on empty items and includes user_id in the record before calling save_order().",
			}},
		}
	case "src/cancel_service.py":
		return blockAnnotation{
			Title:        "Cancel without deleting the order",
			Requirements: []string{"cancel"},
			Rationale: map[string]rationale{"cancel": {
				Intent:   "Cancellation changes the order status so its record can remain available. The service sends the requested order ID, the cancellation status, and the caller’s identity to the storage layer.",
				Evidence: "cancel_order() replaces delete_order() with update_status(order_id, \"cancelled\", user_id).",
			}},
		}
	default:
		return blockAnnotation{
			Title:        "Carry ownership into the storage call",
			Requirements: []string{"cancel"},
			Rationale: map[string]rationale{"cancel": {
				Intent:      "The storage interface now represents a status update instead of a deletion. Its arguments keep the order, requested status, and owner together, showing where a real implementation would enforce ownership and valid status transitions.",
				Evidence:    "update_status() returns the order ID, status, and owner.",
				Uncertainty: "The demo returns a dictionary and makes no database writes.",
			}},
		}
	}
}
