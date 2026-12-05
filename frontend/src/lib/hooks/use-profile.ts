"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { gql, operations } from "@/lib/graphql/client";
import { useSession } from "@/lib/providers/session-provider";
import type {
  FollowCounts,
  FollowRelation,
  FollowStatus,
  Post,
  User,
} from "@/lib/types";

export const profileKeys = {
  user: (username: string) => ["profile", "user", username] as const,
  posts: (userId: string) => ["profile", "posts", userId] as const,
  counts: (userId: string) => ["profile", "counts", userId] as const,
  follow: (viewerId: string, targetId: string) =>
    ["profile", "follow", viewerId, targetId] as const,
  requests: (userId: string) => ["profile", "requests", userId] as const,
};

export function useProfile(username: string, enabled = true) {
  return useQuery({
    queryKey: profileKeys.user(username),
    enabled: enabled && Boolean(username),
    queryFn: async ({ signal }) => {
      const data = await gql<{ getUserByUsername: User }>(
        operations.userByUsername,
        { username },
        signal,
      );
      return data.getUserByUsername;
    },
    retry: false,
  });
}

export function useUpdateProfile() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async (input: {
      id: string;
      name?: string;
      username?: string;
      isPublic?: boolean;
    }) => {
      const data = await gql<{ UpdateUser: User }>(operations.updateProfile, {
        input,
      });
      return data.UpdateUser;
    },
    onSuccess: (user) => {
      queryClient.setQueryData(profileKeys.user(user.username), user);
      void queryClient.invalidateQueries({ queryKey: ["profile"] });
    },
  });
}

export function useAuthorPosts(userId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: profileKeys.posts(userId ?? ""),
    enabled: Boolean(userId) && enabled,
    queryFn: async ({ signal }) => {
      const data = await gql<{ getAllPost: Post[] }>(
        operations.postsByAuthor,
        { authorId: userId },
        signal,
      );
      return data.getAllPost;
    },
  });
}

export function useLikedPosts(userId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: [...profileKeys.posts(userId ?? ""), "liked"] as const,
    enabled: Boolean(userId) && enabled,
    queryFn: async ({ signal }) => {
      const data = await gql<{ getAllLikedPosts: Post[] }>(
        operations.likedPosts,
        { userId },
        signal,
      );
      return data.getAllLikedPosts;
    },
  });
}

export function useFollowCounts(userId: string | undefined) {
  return useQuery({
    queryKey: profileKeys.counts(userId ?? ""),
    enabled: Boolean(userId),
    queryFn: async ({ signal }) => {
      const data = await gql<{ getFollowCounts: FollowCounts }>(
        operations.followCounts,
        { userId },
        signal,
      );
      return data.getFollowCounts;
    },
  });
}

export function useFollowStatus(targetId: string | undefined) {
  const { user } = useSession();
  const enabled = Boolean(user && targetId && user.id !== targetId);

  return useQuery({
    queryKey: profileKeys.follow(user?.id ?? "", targetId ?? ""),
    enabled,
    queryFn: async ({ signal }) => {
      const data = await gql<{ getFollowStatus: FollowStatus }>(
        operations.followStatus,
        { followerId: user!.id, followingId: targetId },
        signal,
      );
      return data.getFollowStatus;
    },
  });
}

export function useToggleFollow(targetId: string | undefined) {
  const queryClient = useQueryClient();
  const { user } = useSession();

  return useMutation({
    mutationFn: async (nextFollowing: boolean) => {
      if (!user || !targetId) throw new Error("Sign in to follow.");
      const query = nextFollowing
        ? operations.followUser
        : operations.unfollowUser;
      const input = nextFollowing
        ? { followerId: user.id, followingId: targetId }
        : { followerId: user.id, followingId: targetId };
      await gql(query, { input });
      return nextFollowing;
    },
    onMutate: async (nextFollowing) => {
      if (!user || !targetId) return {};
      const followKey = profileKeys.follow(user.id, targetId);
      const countsKey = profileKeys.counts(targetId);

      await queryClient.cancelQueries({ queryKey: followKey });
      await queryClient.cancelQueries({ queryKey: countsKey });

      const previousStatus = queryClient.getQueryData<FollowStatus>(followKey);
      const previousCounts = queryClient.getQueryData<FollowCounts>(countsKey);

      queryClient.setQueryData<FollowStatus>(followKey, {
        isFollowing: nextFollowing,
        // Following directly settles any request of ours that was pending.
        isRequested: false,
        followedBy: previousStatus?.followedBy ?? false,
      });
      if (previousCounts) {
        queryClient.setQueryData<FollowCounts>(countsKey, {
          ...previousCounts,
          followersCount: Math.max(
            0,
            previousCounts.followersCount + (nextFollowing ? 1 : -1),
          ),
        });
      }
      return { previousStatus, previousCounts, followKey, countsKey };
    },
    onError: (_error, _next, context) => {
      if (!context?.followKey) return;
      if (context.previousStatus !== undefined) {
        queryClient.setQueryData(context.followKey, context.previousStatus);
      }
      if (context.previousCounts !== undefined) {
        queryClient.setQueryData(context.countsKey, context.previousCounts);
      }
    },
    onSettled: (_data, _error, _next, context) => {
      if (context?.followKey) {
        void queryClient.invalidateQueries({ queryKey: context.followKey });
        void queryClient.invalidateQueries({ queryKey: context.countsKey });
      }
      void queryClient.invalidateQueries({ queryKey: ["feed"] });
    },
  });
}

/** People this user follows, hydrated. The picker's default list. */
export function useFollowingUsers(userId: string | undefined, limit = 30) {
  return useQuery({
    queryKey: ["profile", "following", userId ?? "", limit] as const,
    enabled: Boolean(userId),
    queryFn: async ({ signal }) => {
      const data = await gql<{ getFollowingUsers: User[] }>(
        operations.followingUsers,
        { userId, limit },
        signal,
      );
      return data.getFollowingUsers;
    },
    staleTime: 60_000,
  });
}

/**
 * Batch follow state for a page of people. One request no matter how many rows
 * the picker shows; the viewer id comes from the session, never from the page.
 */
export function useFollowRelations(userIds: string[]) {
  const { user } = useSession();
  const ids = Array.from(new Set(userIds)).sort();

  return useQuery({
    queryKey: ["profile", "relations", user?.id ?? "", ids.join(",")] as const,
    enabled: Boolean(user && ids.length > 0),
    queryFn: async ({ signal }) => {
      const data = await gql<{ getFollowRelations: FollowRelation[] }>(
        operations.followRelations,
        { viewerId: user!.id, userIds: ids },
        signal,
      );
      return data.getFollowRelations;
    },
    staleTime: 30_000,
  });
}

/** Pending requests waiting on this user. Only the recipient may read them. */
export function useFollowRequests(userId: string | undefined, enabled = true) {
  return useQuery({
    queryKey: profileKeys.requests(userId ?? ""),
    enabled: Boolean(userId) && enabled,
    queryFn: async ({ signal }) => {
      const data = await gql<{ getFollowRequests: User[] }>(
        operations.followRequests,
        { userId },
        signal,
      );
      return data.getFollowRequests;
    },
  });
}

/**
 * Send or withdraw a follow request. The button flips immediately (pending),
 * and the server confirms; counts stay untouched until the request is accepted.
 */
export function useRequestFollow(targetId: string | undefined) {
  const queryClient = useQueryClient();
  const { user } = useSession();

  return useMutation({
    mutationFn: async (nextRequested: boolean) => {
      if (!user || !targetId) throw new Error("Sign in to follow.");
      const query = nextRequested
        ? operations.sendFollowRequest
        : operations.cancelFollowRequest;
      await gql(query, {
        input: { followerId: user.id, followingId: targetId },
      });
      return nextRequested;
    },
    onMutate: async (nextRequested) => {
      if (!user || !targetId) return {};
      const followKey = profileKeys.follow(user.id, targetId);
      await queryClient.cancelQueries({ queryKey: followKey });
      const previousStatus = queryClient.getQueryData<FollowStatus>(followKey);
      queryClient.setQueryData<FollowStatus>(followKey, {
        isFollowing: previousStatus?.isFollowing ?? false,
        isRequested: nextRequested,
        followedBy: previousStatus?.followedBy ?? false,
      });
      return { followKey, previousStatus };
    },
    onError: (_error, _next, context) => {
      if (context?.previousStatus !== undefined) {
        queryClient.setQueryData(context.followKey, context.previousStatus);
      }
    },
    onSettled: (_data, _error, _next, context) => {
      if (context?.followKey) {
        void queryClient.invalidateQueries({ queryKey: context.followKey });
      }
      void queryClient.invalidateQueries({ queryKey: ["profile"] });
    },
  });
}

/**
 * Answer a request that is waiting on the signed-in user. Accepting makes the
 * requester a follower right away, so the follower count changes too.
 */
export function useRespondToFollowRequest(userId: string | undefined) {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: async ({
      requesterId,
      accept,
    }: {
      requesterId: string;
      accept: boolean;
    }) => {
      if (!userId) throw new Error("Sign in to answer requests.");
      await gql(
        accept ? operations.acceptFollowRequest : operations.rejectFollowRequest,
        { input: { followerId: requesterId, followingId: userId } },
      );
      return { requesterId, accept };
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["profile"] });
      void queryClient.invalidateQueries({ queryKey: ["feed"] });
    },
  });
}