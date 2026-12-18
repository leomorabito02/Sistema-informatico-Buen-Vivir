package services

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"buenvivir/education/internal/repositories"
)

type KVSyncService interface {
	SyncCourseStatsAsync()
}

type publishedCourseIDLister interface {
	ListPublishedIDs(ctx context.Context) ([]string, error)
}

type kvSyncService struct {
	courseRepo repositories.CourseRepository
	bajas      repositories.CursoBajaRepository
}

// NewKVSyncService creates a KVSyncService that publishes active course counts
// to the Cloudflare Worker, optionally excluding soft-deleted courses.
func NewKVSyncService(courseRepo repositories.CourseRepository, bajas ...repositories.CursoBajaRepository) KVSyncService {
	var bajasRepo repositories.CursoBajaRepository
	if len(bajas) > 0 {
		bajasRepo = bajas[0]
	}
	return &kvSyncService{courseRepo: courseRepo, bajas: bajasRepo}
}

type CourseImpactUpdatePayload struct {
	Courses int `json:"courses"`
}

func (s *kvSyncService) SyncCourseStatsAsync() {
	if s == nil || s.courseRepo == nil {
		return
	}
	workerURL := os.Getenv("WORKER_IMPACT_URL")
	if workerURL == "" {
		return
	}
	syncToken := os.Getenv("WORKER_SYNC_TOKEN")

	go s.performSync(workerURL, syncToken)
}

func (s *kvSyncService) publishedCourseIDs(ctx context.Context) ([]string, error) {
	if lister, ok := s.courseRepo.(publishedCourseIDLister); ok {
		return lister.ListPublishedIDs(ctx)
	}

	courses, err := s.courseRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(courses))
	for _, course := range courses {
		ids = append(ids, course.ID)
	}
	return ids, nil
}

func (s *kvSyncService) countActivePublishedCourses(ctx context.Context) (int, error) {
	ids, err := s.publishedCourseIDs(ctx)
	if err != nil {
		return 0, err
	}

	if s.bajas == nil {
		return len(ids), nil
	}

	bajas, err := s.bajas.IDs(ctx)
	if err != nil {
		return 0, err
	}

	activeCount := 0
	for _, id := range ids {
		if !bajas[id] {
			activeCount++
		}
	}
	return activeCount, nil
}

func (s *kvSyncService) performSync(workerURL, syncToken string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	activeCourses, err := s.countActivePublishedCourses(ctx)
	if err != nil {
		log.Printf("[Education KVSyncService] Error counting active courses for sync: %v", err)
		return
	}

	payload := CourseImpactUpdatePayload{
		Courses: activeCourses,
	}

	jsonBody, err := json.Marshal(payload)
	if err != nil {
		log.Printf("[Education KVSyncService] Error marshaling JSON payload: %v", err)
		return
	}

	// #nosec G704 -- workerURL is an internal endpoint from configuration
	req, err := http.NewRequestWithContext(ctx, "POST", workerURL, bytes.NewBuffer(jsonBody))
	if err != nil {
		log.Printf("[Education KVSyncService] Error creating HTTP request: %v", err)
		return
	}

	req.Header.Set("Content-Type", "application/json")
	if syncToken != "" {
		req.Header.Set("Authorization", "Bearer "+syncToken)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	// #nosec G704 -- outbound POST to configured internal Cloudflare worker
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[Education KVSyncService] Error posting to Cloudflare Worker KV: %v", err)
		return
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("[Education KVSyncService] Worker returned status code %d when updating KV stats", resp.StatusCode)
		return
	}

	log.Printf("[Education KVSyncService] Successfully updated Cloudflare Worker KV stats (Courses: %d)", payload.Courses)
}
