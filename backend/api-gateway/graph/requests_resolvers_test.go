package graph

import (
	"context"
	"testing"

	"github.com/chetansachan/socialflow/api-gateway/graph/model"
	socialflowpb "github.com/chetansachan/socialflow/proto"
	"google.golang.org/grpc"
)

// privacyUserClient answers the single lookup the gateway uses to decide whether
// an account is private. Every other user RPC falls through to the embedded
// interface, which is what a test calling one of those should fail loudly on.
type privacyUserClient struct {
	socialflowpb.UserServiceClient

	public map[string]bool
}

func (c *privacyUserClient) GetUserById(ctx context.Context, req *socialflowpb.GetUserByIdRequest, _ ...grpc.CallOption) (*socialflowpb.GetUserByIdResponse, error) {
	isPublic, known := c.public[req.GetId()]
	if !known {
		// Unknown ids default to public so unrelated assertions are unaffected.
		isPublic = true
	}
	return &socialflowpb.GetUserByIdResponse{User: &socialflowpb.User{
		Id:       req.GetId(),
		Username: req.GetId(),
		Name:     req.GetId(),
		IsPublic: isPublic,
	}}, nil
}

// privacyFollowClient is a configurable follow graph: "does the viewer follow
// this id", "does this id follow the viewer", and "is a request pending".
type privacyFollowClient struct {
	socialflowpb.FollowServiceClient

	following  map[string]bool
	followers  map[string]bool
	requested  map[string]bool
	requesters []string

	lastStatus    *socialflowpb.GetFollowStatusRequest
	lastRelations *socialflowpb.GetFollowRelationsRequest
	accepted      []*socialflowpb.AcceptFollowRequestRequest
	rejected      []*socialflowpb.RejectFollowRequestRequest
}

func (c *privacyFollowClient) GetFollowStatus(ctx context.Context, req *socialflowpb.GetFollowStatusRequest, _ ...grpc.CallOption) (*socialflowpb.GetFollowStatusResponse, error) {
	c.lastStatus = req
	id := req.GetFollowingId()
	return &socialflowpb.GetFollowStatusResponse{
		IsFollowing: c.following[id],
		FollowedBy:  c.followers[id],
		IsRequested: c.requested[id],
	}, nil
}

func (c *privacyFollowClient) GetFollowRelations(ctx context.Context, req *socialflowpb.GetFollowRelationsRequest, _ ...grpc.CallOption) (*socialflowpb.GetFollowRelationsResponse, error) {
	c.lastRelations = req
	relations := make([]*socialflowpb.FollowRelation, 0, len(req.GetUserIds()))
	for _, id := range req.GetUserIds() {
		relations = append(relations, &socialflowpb.FollowRelation{
			UserId:        id,
			IsFollowing:   c.following[id],
			FollowsViewer: c.followers[id],
			IsRequested:   c.requested[id],
		})
	}
	return &socialflowpb.GetFollowRelationsResponse{Relations: relations}, nil
}

func (c *privacyFollowClient) GetFollowRequests(ctx context.Context, req *socialflowpb.GetFollowRequestsRequest, _ ...grpc.CallOption) (*socialflowpb.GetFollowRequestsResponse, error) {
	return &socialflowpb.GetFollowRequestsResponse{RequesterIds: c.requesters}, nil
}

func (c *privacyFollowClient) AcceptFollowRequest(ctx context.Context, req *socialflowpb.AcceptFollowRequestRequest, _ ...grpc.CallOption) (*socialflowpb.AcceptFollowRequestResponse, error) {
	c.accepted = append(c.accepted, req)
	return &socialflowpb.AcceptFollowRequestResponse{Message: "request accepted"}, nil
}

func (c *privacyFollowClient) RejectFollowRequest(ctx context.Context, req *socialflowpb.RejectFollowRequestRequest, _ ...grpc.CallOption) (*socialflowpb.RejectFollowRequestResponse, error) {
	c.rejected = append(c.rejected, req)
	return &socialflowpb.RejectFollowRequestResponse{Message: "request rejected"}, nil
}

func TestCanViewAuthorContentRespectsPrivacy(t *testing.T) {
	users := &privacyUserClient{public: map[string]bool{"open": true, "closed": false}}
	follows := &privacyFollowClient{}
	resolver := &Resolver{UserClient: users, FollowClient: follows}

	cases := []struct {
		name          string
		ctx           context.Context
		authorID      string
		followsAuthor bool
		want          bool
	}{
		{"public account, anonymous", context.Background(), "open", false, true},
		{"private account, anonymous", context.Background(), "closed", false, false},
		{"private account, stranger", viewerContext("u1"), "closed", false, false},
		{"private account, accepted follower", viewerContext("u1"), "closed", true, true},
		{"private account, the owner", viewerContext("closed"), "closed", false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			follows.following = map[string]bool{"closed": tc.followsAuthor}
			got, err := resolver.canViewAuthorContent(tc.ctx, tc.authorID)
			if err != nil {
				t.Fatalf("canViewAuthorContent: %v", err)
			}
			if got != tc.want {
				t.Fatalf("viewable = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMessagePolicyKeepsStrangersInRequests(t *testing.T) {
	users := &privacyUserClient{public: map[string]bool{"open": true, "closed": false}}
	follows := &privacyFollowClient{}
	resolver := &Resolver{UserClient: users, FollowClient: follows}

	cases := []struct {
		name          string
		recipientID   string
		followed      bool
		followsViewer bool
		wantAllowed   bool
		wantRequest   bool
	}{
		{"public stranger", "open", false, false, true, true},
		{"public, viewer already follows", "open", true, false, true, false},
		{"public, recipient follows viewer", "open", false, true, true, false},
		{"private stranger", "closed", false, false, false, false},
		{"private, viewer follows", "closed", true, false, true, false},
		{"private, recipient follows viewer", "closed", false, true, true, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			follows.following = map[string]bool{tc.recipientID: tc.followed}
			follows.followers = map[string]bool{tc.recipientID: tc.followsViewer}
			allowed, asRequest, err := resolver.messagePolicy(context.Background(), "u1", tc.recipientID)
			if err != nil {
				t.Fatalf("messagePolicy: %v", err)
			}
			if allowed != tc.wantAllowed || asRequest != tc.wantRequest {
				t.Fatalf("policy = (%v, %v), want (%v, %v)", allowed, asRequest, tc.wantAllowed, tc.wantRequest)
			}
		})
	}
}

func TestCreateConversationStartsARequestForAStranger(t *testing.T) {
	chats := &fakeChatClient{}
	follows := &privacyFollowClient{}
	resolver := &mutationResolver{&Resolver{
		ChatClient:   chats,
		UserClient:   &privacyUserClient{public: map[string]bool{"u2": true}},
		FollowClient: follows,
	}}

	if _, err := resolver.CreateConversation(chatLoaderContext("u1", "u2"), model.CreateConversationInput{
		ParticipantIds: []string{"u2"},
	}); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}
	if chats.createRequest == nil || !chats.createRequest.GetAsRequest() {
		t.Fatalf("request = %+v, want asRequest", chats.createRequest)
	}
}

func TestCreateConversationRefusesAPrivateStranger(t *testing.T) {
	chats := &fakeChatClient{}
	resolver := &mutationResolver{&Resolver{
		ChatClient:   chats,
		UserClient:   &privacyUserClient{public: map[string]bool{"u2": false}},
		FollowClient: &privacyFollowClient{},
	}}

	_, err := resolver.CreateConversation(chatLoaderContext("u1", "u2"), model.CreateConversationInput{
		ParticipantIds: []string{"u2"},
	})
	if err == nil {
		t.Fatal("expected a private account to be refused")
	}
	if chats.createRequest != nil {
		t.Fatal("the service must not be called when the policy already refused")
	}
}

func TestFollowRequestMutationsUseTheVerifiedViewer(t *testing.T) {
	follows := &privacyFollowClient{}
	resolver := &mutationResolver{&Resolver{FollowClient: follows}}

	// A client cannot send a request that claims to come from someone else.
	if _, err := resolver.SendFollowRequest(viewerContext("u1"), model.FollowUserInput{
		FollowerID:  "u2",
		FollowingID: "u3",
	}); err == nil {
		t.Fatal("expected a spoofed follower id to be rejected")
	}

	if _, err := resolver.AcceptFollowRequest(viewerContext("u1"), model.FollowUserInput{
		FollowerID:  "u2",
		FollowingID: "u1",
	}); err != nil {
		t.Fatalf("AcceptFollowRequest: %v", err)
	}
	if len(follows.accepted) != 1 || follows.accepted[0].GetTargetId() != "u1" || follows.accepted[0].GetRequesterId() != "u2" {
		t.Fatalf("accepted = %+v", follows.accepted)
	}

	if _, err := resolver.RejectFollowRequest(viewerContext("u1"), model.FollowUserInput{
		FollowerID:  "u2",
		FollowingID: "u1",
	}); err != nil {
		t.Fatalf("RejectFollowRequest: %v", err)
	}
	if len(follows.rejected) != 1 || follows.rejected[0].GetRequesterId() != "u2" {
		t.Fatalf("rejected = %+v", follows.rejected)
	}
}

func TestGetFollowRequestsHydratesEveryRequester(t *testing.T) {
	follows := &privacyFollowClient{requesters: []string{"u2"}}
	resolver := &queryResolver{&Resolver{FollowClient: follows}}

	users, err := resolver.GetFollowRequests(chatLoaderContext("u2"), "u1")
	if err != nil {
		t.Fatalf("GetFollowRequests: %v", err)
	}
	if len(users) != 1 || users[0].ID != "u2" {
		t.Fatalf("users = %+v", users)
	}

	// Requests are the recipient's alone.
	if _, err := resolver.GetFollowRequests(viewerContext("u1"), "u2"); err == nil {
		t.Fatal("expected another user's requests to be refused")
	}
}

func TestGetFollowRelationsMapsEveryRow(t *testing.T) {
	follows := &privacyFollowClient{
		following: map[string]bool{"u2": true},
		followers: map[string]bool{"u3": true},
		requested: map[string]bool{"u4": true},
	}
	resolver := &queryResolver{&Resolver{FollowClient: follows}}

	relations, err := resolver.GetFollowRelations(viewerContext("u1"), "u1", []string{"u2", "u3", "u4"})
	if err != nil {
		t.Fatalf("GetFollowRelations: %v", err)
	}
	if len(relations) != 3 {
		t.Fatalf("relations = %+v", relations)
	}
	if !relations[0].IsFollowing || relations[0].FollowsViewer {
		t.Fatalf("u2 = %+v", relations[0])
	}
	if !relations[1].FollowsViewer {
		t.Fatalf("u3 = %+v", relations[1])
	}
	if !relations[2].IsRequested {
		t.Fatalf("u4 = %+v", relations[2])
	}
	if follows.lastRelations.GetViewerId() != "u1" {
		t.Fatalf("viewer = %q", follows.lastRelations.GetViewerId())
	}
}

func TestMyConversationsForwardsRequestsOnly(t *testing.T) {
	chats := &fakeChatClient{listResponse: &socialflowpb.ListConversationsResponse{
		PendingRequestCount: 2,
	}}
	resolver := &queryResolver{&Resolver{ChatClient: chats, FollowClient: &privacyFollowClient{}}}

	requestsOnly := true
	connection, err := resolver.MyConversations(chatLoaderContext("u1", "u2"), nil, nil, &requestsOnly)
	if err != nil {
		t.Fatalf("MyConversations: %v", err)
	}
	if !chats.listReq.GetRequestsOnly() {
		t.Fatalf("request = %+v, want requestsOnly", chats.listReq)
	}
	if connection.PendingRequestCount != 2 {
		t.Fatalf("pending = %d, want 2", connection.PendingRequestCount)
	}
}
