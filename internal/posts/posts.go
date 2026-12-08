package posts

import "context"

type Post struct {
	CreatedAt    int64  `dynamodbav:"createdAt,omitempty"`
	NoticeOrder  int    `dynamodbav:"noticeOrder,omitempty"`
	Deleted      bool   `dynamodbav:"deleted,omitempty"`
	Solution     string `dynamodbav:"solution"`
	Slug         string `dynamodbav:"slug"`
	Title        string `dynamodbav:"title"`
	Category     string `dynamodbav:"category"`
	Summary      string `dynamodbav:"summary"`
	ReferenceURL string `dynamodbav:"referenceUrl"`
	Body         string `dynamodbav:"body"`
	Label        string `dynamodbav:"-"`
}

type Store interface {
	List(ctx context.Context, solution string) ([]Post, error)
	Get(ctx context.Context, solution, slug string) (Post, bool, error)
}

type Samples []Post

func (samples Samples) List(_ context.Context, solution string) ([]Post, error) {
	var result []Post
	for _, post := range samples {
		if post.Solution == solution {
			result = append(result, post)
		}
	}
	return result, nil
}

func (samples Samples) Get(_ context.Context, solution, slug string) (Post, bool, error) {
	for _, post := range samples {
		if post.Solution == solution && post.Slug == slug {
			return post, true, nil
		}
	}
	return Post{}, false, nil
}
