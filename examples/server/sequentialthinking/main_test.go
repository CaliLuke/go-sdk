// Copyright 2025 The Go MCP SDK Authors. All rights reserved.
// Use of this source code is governed by an MIT-style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestStartThinking(t *testing.T) {
	// Reset store for clean test
	store = NewSessionStore()

	ctx := context.Background()

	args := StartThinkingArgs{
		Problem:        "How to implement a binary search algorithm",
		SessionID:      "test_session",
		EstimatedSteps: 5,
	}

	result, _, err := StartThinking(ctx, nil, args)
	if err != nil {
		t.Fatalf("StartThinking() error = %v", err)
	}

	if len(result.Content) == 0 {
		t.Fatal("No content in result")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "test_session") {
		t.Error("Result should contain session ID")
	}

	if !strings.Contains(textContent.Text, "How to implement a binary search algorithm") {
		t.Error("Result should contain the problem statement")
	}

	// Verify session was stored
	session, exists := store.Session("test_session")
	if !exists {
		t.Fatal("Session was not stored")
	}

	if session.Problem != args.Problem {
		t.Errorf("Expected problem %s, got %s", args.Problem, session.Problem)
	}

	if session.EstimatedTotal != 5 {
		t.Errorf("Expected estimated total 5, got %d", session.EstimatedTotal)
	}

	if session.Status != "active" {
		t.Errorf("Expected status 'active', got %s", session.Status)
	}
}

func TestContinueThinking(t *testing.T) {
	// Reset store and create initial session
	store = NewSessionStore()

	// First start a thinking session
	ctx := context.Background()
	startArgs := StartThinkingArgs{
		Problem:        "Test problem",
		SessionID:      "test_continue",
		EstimatedSteps: 3,
	}

	_, _, err := StartThinking(ctx, nil, startArgs)
	if err != nil {
		t.Fatalf("StartThinking() error = %v", err)
	}

	// Now continue thinking
	continueArgs := ContinueThinkingArgs{
		SessionID: "test_continue",
		Thought:   "First thought: I need to understand the problem",
	}

	result, _, err := ContinueThinking(ctx, nil, continueArgs)
	if err != nil {
		t.Fatalf("ContinueThinking() error = %v", err)
	}

	// Verify result
	if len(result.Content) == 0 {
		t.Fatal("No content in result")
	}

	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "Step 1") {
		t.Error("Result should contain step number")
	}

	// Verify session was updated
	session, exists := store.Session("test_continue")
	if !exists {
		t.Fatal("Session not found")
	}

	if len(session.Thoughts) != 1 {
		t.Errorf("Expected 1 thought, got %d", len(session.Thoughts))
	}

	if session.Thoughts[0].Content != continueArgs.Thought {
		t.Errorf("Expected thought content %s, got %s", continueArgs.Thought, session.Thoughts[0].Content)
	}

	if session.CurrentThought != 1 {
		t.Errorf("Expected current thought 1, got %d", session.CurrentThought)
	}
}

func TestContinueThinkingWithCompletion(t *testing.T) {
	// Reset store and create initial session
	store = NewSessionStore()

	ctx := context.Background()
	startArgs := StartThinkingArgs{
		Problem:   "Simple test",
		SessionID: "test_completion",
	}

	_, _, err := StartThinking(ctx, nil, startArgs)
	if err != nil {
		t.Fatalf("StartThinking() error = %v", err)
	}

	// Continue with completion flag
	nextNeeded := false
	continueArgs := ContinueThinkingArgs{
		SessionID:  "test_completion",
		Thought:    "Final thought",
		NextNeeded: &nextNeeded,
	}

	result, _, err := ContinueThinking(ctx, nil, continueArgs)
	if err != nil {
		t.Fatalf("ContinueThinking() error = %v", err)
	}

	// Check completion message
	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "completed") {
		t.Error("Result should indicate completion")
	}

	// Verify session status
	session, exists := store.Session("test_completion")
	if !exists {
		t.Fatal("Session not found")
	}

	if session.Status != "completed" {
		t.Errorf("Expected status 'completed', got %s", session.Status)
	}
}

func TestContinueThinkingRevision(t *testing.T) {
	// Setup session with existing thoughts
	store = NewSessionStore()
	session := &ThinkingSession{
		ID:      "test_revision",
		Problem: "Test problem",
		Thoughts: []*Thought{
			{Index: 1, Content: "Original thought", Created: time.Now()},
			{Index: 2, Content: "Second thought", Created: time.Now()},
		},
		CurrentThought: 2,
		EstimatedTotal: 3,
		Status:         "active",
		Created:        time.Now(),
		LastActivity:   time.Now(),
	}
	store.SetSession(session)

	ctx := context.Background()
	reviseStep := 1
	continueArgs := ContinueThinkingArgs{
		SessionID:  "test_revision",
		Thought:    "Revised first thought",
		ReviseStep: &reviseStep,
	}

	result, _, err := ContinueThinking(ctx, nil, continueArgs)
	if err != nil {
		t.Fatalf("ContinueThinking() error = %v", err)
	}

	// Verify revision message
	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	if !strings.Contains(textContent.Text, "Revised step 1") {
		t.Error("Result should indicate revision")
	}

	// Verify thought was revised
	updatedSession, _ := store.Session("test_revision")
	if updatedSession.Thoughts[0].Content != "Revised first thought" {
		t.Error("First thought should be revised")
	}

	if !updatedSession.Thoughts[0].Revised {
		t.Error("First thought should be marked as revised")
	}
}

func TestContinueThinkingBranching(t *testing.T) {
	store = NewSessionStore()
	store.SetSession(&ThinkingSession{ID: "parent", Thoughts: []*Thought{{Content: "first"}}})
	_, _, err := ContinueThinking(t.Context(), nil, ContinueThinkingArgs{SessionID: "parent", CreateBranch: true})
	if err != nil {
		t.Fatal(err)
	}
	parent, _ := store.Session("parent")
	if len(parent.Branches) != 1 {
		t.Fatalf("branches = %v, want one", parent.Branches)
	}
	child, ok := store.Session(parent.Branches[0])
	if !ok || len(child.Thoughts) != 1 || child.Thoughts[0].Content != "first" {
		t.Fatalf("branch did not inherit thoughts: %+v", child)
	}
	if child.Thoughts[0] == parent.Thoughts[0] {
		t.Error("branch shares a thought with its parent")
	}
}

func TestConcurrentBranchesPreserveExistingSession(t *testing.T) {
	store = NewSessionStore()
	store.SetSession(&ThinkingSession{ID: "parent"})
	occupied := &ThinkingSession{ID: "parent_branch_1", Problem: "keep me"}
	store.SetSession(occupied)

	const count = 8
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			_, _, err := ContinueThinking(t.Context(), nil, ContinueThinkingArgs{SessionID: "parent", CreateBranch: true})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if got, _ := store.Session(occupied.ID); got != occupied {
		t.Errorf("existing session was replaced by %+v", got)
	}
	parent, _ := store.Session("parent")
	if len(parent.Branches) != count {
		t.Fatalf("got %d branches, want %d", len(parent.Branches), count)
	}
	seen := map[string]bool{occupied.ID: true}
	for _, id := range parent.Branches {
		if _, ok := store.Session(id); !ok || seen[id] {
			t.Errorf("missing or reused branch ID %q", id)
		}
		seen[id] = true
	}
}

func TestSessionUpdateAfterReplacement(t *testing.T) {
	s := NewSessionStore()
	s.SetSession(&ThinkingSession{ID: "id", Problem: "original"})
	replaced := false
	err := s.CompareAndSwap("id", func(session *ThinkingSession) (*ThinkingSession, error) {
		if !replaced {
			// Restart under the same ID between the read and the commit.
			s.SetSession(&ThinkingSession{ID: "id", Problem: "replacement"})
			replaced = true
		}
		session.CurrentThought++
		return session, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Session("id")
	if got.Problem != "replacement" || got.CurrentThought != 1 {
		t.Fatalf("expected update on replacement session, got %+v", got)
	}
}

func TestReviewThinking(t *testing.T) {
	// Setup session with thoughts
	store = NewSessionStore()
	session := &ThinkingSession{
		ID:      "test_review",
		Problem: "Complex problem",
		Thoughts: []*Thought{
			{Index: 1, Content: "First thought", Created: time.Now(), Revised: false},
			{Index: 2, Content: "Second thought", Created: time.Now(), Revised: true},
			{Index: 3, Content: "Final thought", Created: time.Now(), Revised: false},
		},
		CurrentThought: 3,
		EstimatedTotal: 3,
		Status:         "completed",
		Created:        time.Now(),
		LastActivity:   time.Now(),
		Branches:       []string{"test_review_branch_1"},
	}
	store.SetSession(session)

	ctx := context.Background()
	reviewArgs := ReviewThinkingArgs{
		SessionID: "test_review",
	}

	result, _, err := ReviewThinking(ctx, nil, reviewArgs)
	if err != nil {
		t.Fatalf("ReviewThinking() error = %v", err)
	}

	// Verify review content
	textContent, ok := result.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatal("Expected TextContent")
	}

	reviewText := textContent.Text

	if !strings.Contains(reviewText, "test_review") {
		t.Error("Review should contain session ID")
	}

	if !strings.Contains(reviewText, "Complex problem") {
		t.Error("Review should contain problem")
	}

	if !strings.Contains(reviewText, "completed") {
		t.Error("Review should contain status")
	}

	if !strings.Contains(reviewText, "Steps: 3 of ~3") {
		t.Error("Review should contain step count")
	}

	if !strings.Contains(reviewText, "First thought") {
		t.Error("Review should contain first thought")
	}

	if !strings.Contains(reviewText, "(revised)") {
		t.Error("Review should indicate revised thoughts")
	}

	if !strings.Contains(reviewText, "test_review_branch_1") {
		t.Error("Review should list branches")
	}
}

func TestThinkingHistory(t *testing.T) {
	store = NewSessionStore()
	ctx := t.Context()
	ct, st := mcp.NewInMemoryTransports()
	server, err := newServer().Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil)
	session, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	templates, err := session.ListResourceTemplates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(templates.ResourceTemplates) != 1 || templates.ResourceTemplates[0].URITemplate != "thinking://{sessionId}" {
		t.Errorf("expected session resource template, got %v", templates.ResourceTemplates)
	}

	reserved, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "start_thinking",
		Arguments: StartThinkingArgs{SessionID: "sessions", Problem: "Reserved ID"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reserved.IsError {
		t.Fatal("start_thinking accepted the collection ID")
	}

	sessionsByURI := map[string]string{
		"thinking://session1":         "session1",
		"thinking://second%20session": "second session",
		"thinking://sessions%2F1":     "sessions/1",
		"thinking://sessions%252F1":   "sessions%2F1",
	}
	for _, id := range sessionsByURI {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "start_thinking",
			Arguments: StartThinkingArgs{SessionID: id, Problem: "Problem for " + id},
		})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError {
			t.Fatalf("start_thinking failed: %v", result.Content)
		}
	}

	read := func(uri string, dst any) {
		t.Helper()
		result, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if err != nil {
			t.Fatalf("read %s: %v", uri, err)
		}
		if len(result.Contents) != 1 || result.Contents[0].URI != uri || result.Contents[0].MIMEType != "application/json" {
			t.Fatalf("invalid contents for %s: %v", uri, result.Contents)
		}
		if err := json.Unmarshal([]byte(result.Contents[0].Text), dst); err != nil {
			t.Fatal(err)
		}
	}
	var sessions []ThinkingSession
	read("thinking://sessions", &sessions)
	if len(sessions) != len(sessionsByURI) {
		t.Errorf("got %d sessions, want %d", len(sessions), len(sessionsByURI))
	}

	for uri, id := range sessionsByURI {
		var got ThinkingSession
		read(uri, &got)
		if got.ID != id || got.Problem != "Problem for "+id {
			t.Errorf("wrong session for %s: %+v", uri, got)
		}
	}

	for _, uri := range []string{"thinking://missing", "thinking://session1/extra", "other://session1"} {
		_, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: uri})
		if !errors.Is(err, mcp.ResourceNotFoundError(uri)) {
			t.Errorf("read %s: got %v, want resource not found", uri, err)
		}
	}
}

func TestInvalidOperations(t *testing.T) {
	store = NewSessionStore()
	ctx := context.Background()

	// Test continue thinking with non-existent session
	continueArgs := ContinueThinkingArgs{
		SessionID: "nonexistent",
		Thought:   "Some thought",
	}

	_, _, err := ContinueThinking(ctx, nil, continueArgs)
	if err == nil {
		t.Error("Expected error for non-existent session")
	}

	// Test review with non-existent session
	reviewArgs := ReviewThinkingArgs{
		SessionID: "nonexistent",
	}

	_, _, err = ReviewThinking(ctx, nil, reviewArgs)
	if err == nil {
		t.Error("Expected error for non-existent session in review")
	}

	// Test invalid revision step
	session := &ThinkingSession{
		ID:             "test_invalid",
		Problem:        "Test",
		Thoughts:       []*Thought{{Index: 1, Content: "Thought", Created: time.Now()}},
		CurrentThought: 1,
		EstimatedTotal: 2,
		Status:         "active",
		Created:        time.Now(),
		LastActivity:   time.Now(),
	}
	store.SetSession(session)

	reviseStep := 5 // Invalid step number
	invalidReviseArgs := ContinueThinkingArgs{
		SessionID:  "test_invalid",
		Thought:    "Revised",
		ReviseStep: &reviseStep,
	}

	_, _, err = ContinueThinking(ctx, nil, invalidReviseArgs)
	if err == nil {
		t.Error("Expected error for invalid revision step")
	}
}
