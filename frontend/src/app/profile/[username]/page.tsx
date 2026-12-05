"use client";

import * as React from "react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import {
  ArrowLeft,
  CalendarDays,
  Check,
  Lock,
  MailPlus,
  UserX,
  X,
} from "lucide-react";
import { notify } from "@/lib/toast";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { PostCard, PostSkeleton } from "@/components/feed/post-card";
import { absoluteDate } from "@/lib/format";
import { countUp } from "@/lib/motion";
import {
  useAuthorPosts,
  useFollowCounts,
  useFollowRequests,
  useFollowStatus,
  useLikedPosts,
  useProfile,
  useRequestFollow,
  useRespondToFollowRequest,
  useToggleFollow,
} from "@/lib/hooks/use-profile";
import { useLike } from "@/lib/hooks/use-feed";
import { useStartConversation } from "@/lib/hooks/use-chat";
import { EditProfileDialog } from "@/components/profile/edit-profile-dialog";
import { useSession } from "@/lib/providers/session-provider";
import type { User } from "@/lib/types";

export default function ProfilePage() {
  const params = useParams<{ username: string }>();
  const username = params?.username ?? "";
  const router = useRouter();
  const { user: viewer, status } = useSession();

  // The viewer already is the profile for their own handle: skip the user
  // request and let posts, counts, and likes start immediately.
  const selfByName = Boolean(viewer && viewer.username === username);
  const profile = useProfile(username, !selfByName);
  const person = selfByName ? (viewer ?? undefined) : profile.data;
  const isSelf = Boolean(viewer && person && viewer.id === person.id);
  const followStatus = useFollowStatus(person?.id);
  // A private grid stays closed until this viewer is an accepted follower, so
  // the query itself is not even sent while the account is locked.
  const isFollowing = followStatus.data?.isFollowing ?? false;
  const followsViewer = followStatus.data?.followedBy ?? false;
  const isRequested = followStatus.data?.isRequested ?? false;
  const canViewPosts = isSelf || Boolean(person?.isPublic) || isFollowing;
  const posts = useAuthorPosts(person?.id, canViewPosts);
  const counts = useFollowCounts(person?.id);
  const follow = useToggleFollow(person?.id);
  const requestFollow = useRequestFollow(person?.id);
  const requests = useFollowRequests(person?.id, isSelf);
  const respondToRequest = useRespondToFollowRequest(person?.id);
  // The like button on a profile card was rendered without a handler, so the
  // heart there was inert: the feed worked because the home page wires this
  // mutation, and the profile page did not.
  const like = useLike();
  const startConversation = useStartConversation();

  const [tab, setTab] = React.useState<"posts" | "likes">("posts");

  const liked = useLikedPosts(person?.id, isSelf);

  if (!selfByName && profile.isLoading) {
    return (
      <>
        <div>
          <div className="sf-skeleton h-44 w-full rounded-none" aria-hidden="true" />
          <div className="px-4">
            <div
              className="sf-skeleton -mt-[68px] size-28 rounded-full ring-4 ring-page"
              aria-hidden="true"
            />
            <div className="mt-3 space-y-2" aria-hidden="true">
              <div className="sf-skeleton h-6 w-48 rounded" />
              <div className="sf-skeleton h-3 w-32 rounded" />
            </div>
          </div>
          <div className="mt-6">
            <PostSkeleton />
            <PostSkeleton />
          </div>
        </div>
      </>
    );
  }

  if (!person || (!selfByName && profile.error)) {
    return (
      <>
        <div className="px-8 py-20 text-center">
          <UserX className="mx-auto size-icon-lg text-tertiary" aria-hidden="true" />
          <h2 className="mt-4 font-display text-3xl text-primary">
            @{username} wasn&rsquo;t found
          </h2>
          <p className="mx-auto mt-2 max-w-sm text-sm text-secondary">
            The handle may have changed, or the account no longer exists.
          </p>
          <Button asChild variant="secondary" size="md" className="mt-6">
            <Link href="/explore">Search for people</Link>
          </Button>
        </div>
      </>
    );
  }

  const isPrivate = !person.isPublic;
  // Same rule as the gateway: a private account is reachable only when one
  // side already follows the other.
  const canMessage = !isPrivate || isSelf || isFollowing || followsViewer;
  // Approval is only needed when neither side follows the other; a private
  // account that already follows the viewer can be followed back directly.
  const needsApproval = isPrivate && !isFollowing && !followsViewer;
  const onMessage = () => {
    startConversation.mutate(person.id, {
      onSuccess: (conversation) => router.push(`/messages/${conversation.id}`),
      onError: (error) =>
        notify.error("Could not open the conversation", error.message),
    });
  };

  return (
    <>
      <div className="sticky top-0 z-[calc(var(--z-sticky)-1)] flex items-center gap-3 border-b border-line bg-page/85 px-3 py-2 backdrop-blur-xl">
        <Button
          variant="ghost"
          size="icon"
          aria-label="Back"
          onClick={() => router.back()}
        >
          <ArrowLeft className="size-icon-sm" aria-hidden="true" />
        </Button>
        <div className="min-w-0">
          <h2 className="truncate font-sans text-lg font-semibold text-primary">{person.name}</h2>
          <p className="font-mono text-xs text-tertiary">
            {canViewPosts ? `${posts.data?.length ?? 0} posts` : "Private account"}
          </p>
        </div>
      </div>

      <div
        aria-hidden="true"
        className="relative z-0 h-44 w-full overflow-hidden bg-surface sm:h-52"
      >
        <div className="absolute inset-0 bg-accent-gradient opacity-70" />
        <div className="absolute inset-0 bg-[radial-gradient(circle_at_18%_20%,rgba(255,255,255,0.32),transparent_42%)]" />
        <div className="absolute inset-0 bg-page/15" />
        <div className="absolute -bottom-24 right-8 size-56 rounded-full bg-page/30 blur-3xl" />
      </div>

      <div className="relative z-[1] px-4">
        {/* Avatar and actions share a row, the way X lays a profile out: the
            name then sits immediately under the avatar rather than below a
            second row of its own.

            The negative margin belongs to the avatar alone -- it is the only
            element meant to overlap the cover. The actions sit in normal flow at
            the row's end, so they can never land on the cover, which is how the
            cover used to show through the secondary button's transparent
            background. */}
        <div className="flex items-end justify-between gap-3">
          <div className="-mt-[68px] sm:-mt-[76px]">
            <Avatar
              name={person.name}
              handle={person.username}
              size="2xl"
              className="ring-4 ring-page"
            />
          </div>

          <div className="mb-2 flex shrink-0 flex-wrap items-center justify-end gap-2">
            {isSelf ? (
              <EditProfileDialog user={person} />
            ) : status !== "authenticated" ? (
              <Button asChild size="md">
                <Link href="/login">Sign in to follow</Link>
              </Button>
            ) : (
              <>
                <Button
                  variant="secondary"
                  size="icon"
                  aria-label={
                    canMessage
                      ? `Message ${person.name}`
                      : `You cannot message ${person.name} because the account is private`
                  }
                  title={
                    canMessage
                      ? undefined
                      : "You can't message a private account until one of you follows the other."
                  }
                  disabled={!canMessage}
                  onClick={onMessage}
                  loading={startConversation.isPending}
                >
                  <MailPlus className="size-icon-sm" aria-hidden="true" />
                </Button>
                <Button
                  variant={isFollowing || isRequested ? "secondary" : "primary"}
                  size="md"
                  loading={
                    needsApproval || isRequested
                      ? requestFollow.isPending
                      : follow.isPending
                  }
                  aria-label={
                    isFollowing
                      ? `Unfollow ${person.name}`
                      : isRequested
                        ? `Cancel follow request to ${person.name}`
                        : needsApproval
                          ? `Request to follow ${person.name}`
                          : `Follow ${person.name}`
                  }
                  onClick={() => {
                    // A private account is not followed by pressing Follow; the
                    // owner has to accept first.
                    if (needsApproval || isRequested) {
                      const next = !isRequested;
                      requestFollow.mutate(next, {
                        onSuccess: () =>
                          notify.success(
                            next
                              ? `Request sent to ${person.name}`
                              : `Request to ${person.name} withdrawn`,
                          ),
                        onError: (error) =>
                          notify.error("Could not update the request", error.message),
                      });
                      return;
                    }
                    follow.mutate(!isFollowing, {
                      onSuccess: () =>
                        notify.success(
                          isFollowing
                            ? `Unfollowed ${person.name}`
                            : `Following ${person.name}`,
                        ),
                      onError: (error) =>
                        notify.error("Could not update follow", error.message),
                    });
                  }}
                >
                  {isFollowing
                    ? "Following"
                    : isRequested
                      ? "Requested"
                      : needsApproval
                        ? "Request"
                        : "Follow"}
                </Button>
              </>
            )}
          </div>
        </div>

        <div className="mt-3">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="font-display text-4xl leading-none text-primary">
              {person.name}
            </h2>
            {!person.isPublic ? (
              <span className="inline-flex items-center gap-1 rounded-full border border-line px-2 py-0.5 font-mono text-2xs uppercase tracking-mono text-tertiary">
                <Lock className="size-3" aria-hidden="true" />
                Private
              </span>
            ) : null}
          </div>
          <p className="mt-1 font-mono text-sm text-tertiary">@{person.username}</p>

          <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm text-tertiary">
            <span className="inline-flex items-center gap-1.5">
              <CalendarDays className="size-icon-xs" aria-hidden="true" />
              Joined {absoluteDate(person.createdAt)}
            </span>
            <span className="inline-flex items-center gap-1.5 font-mono text-xs">
              SocialFlow
            </span>
          </div>

          <dl className="mt-4 flex items-center gap-6">
            <div>
              <dt className="sr-only">Posts</dt>
              <dd className="font-sans text-sm text-secondary">
                {canViewPosts ? (
                  <>
                    <AnimatedCount value={posts.data?.length ?? 0} />
                    <span className="ml-1 text-tertiary">Posts</span>
                  </>
                ) : (
                  <span className="text-tertiary">— Posts</span>
                )}
              </dd>
            </div>
            <div>
              <dt className="sr-only">Following</dt>
              <dd className="font-sans text-sm text-secondary">
                <AnimatedCount value={counts.data?.followingCount ?? 0} />
                <span className="ml-1 text-tertiary">Following</span>
              </dd>
            </div>
            <div>
              <dt className="sr-only">Followers</dt>
              <dd className="font-sans text-sm text-secondary">
                <AnimatedCount value={counts.data?.followersCount ?? 0} />
                <span className="ml-1 text-tertiary">Followers</span>
              </dd>
            </div>
          </dl>
        </div>
      </div>

      <div className="mt-4">
        <Tabs
          value={tab}
          onValueChange={(value) => setTab(value as "posts" | "likes")}
        >
          <TabsList aria-label="Profile sections">
            <TabsTrigger value="posts">Posts</TabsTrigger>
            {isSelf ? <TabsTrigger value="likes">Likes</TabsTrigger> : null}
          </TabsList>
        </Tabs>
      </div>

      {isSelf && requests.data && requests.data.length > 0 ? (
        <FollowRequestsCard requests={requests.data} respond={respondToRequest} />
      ) : null}

      {!canViewPosts ? (
        <div className="px-8 py-16 text-center">
          <span className="mx-auto grid size-14 place-items-center rounded-full border border-line text-tertiary">
            <Lock className="size-icon-md" aria-hidden="true" />
          </span>
          <h4 className="mt-4 font-display text-2xl text-primary">
            This account is private
          </h4>
          <p className="mx-auto mt-2 max-w-sm text-sm leading-relaxed text-secondary">
            {isRequested
              ? `Request sent. ${person.name} has to accept it before their posts show here.`
              : `Follow ${person.name} to see their posts.`}
          </p>
        </div>
      ) : tab === "posts" ? (
        posts.isLoading ? (
          <div>
            <PostSkeleton />
            <PostSkeleton />
          </div>
        ) : posts.data && posts.data.length > 0 ? (
          <div>
            {posts.data.map((post, index) => (
              <PostCard
                key={post.id}
                post={post}
                priority={index < 2}
                onLike={(target, nextLiked) =>
                  like.mutate({ post: target, liked: nextLiked })
                }
              />
            ))}
          </div>
        ) : (
          <div className="px-8 py-16 text-center">
            <h4 className="font-display text-2xl text-primary">No posts yet</h4>
            <p className="mt-2 text-sm text-secondary">
              {isSelf
                ? "Your first post is one thought away."
                : `${person.name} hasn’t posted yet.`}
            </p>
            {isSelf ? (
              <Button asChild size="md" className="mt-5">
                <Link href="/">Write a post</Link>
              </Button>
            ) : null}
          </div>
        )
      ) : liked.isLoading ? (
        <div>
          <PostSkeleton />
          <PostSkeleton />
        </div>
      ) : liked.data && liked.data.length > 0 ? (
        <div>
          {liked.data.map((post, index) => (
            <PostCard
              key={post.id}
              post={post}
              priority={index < 2}
              onLike={(target, nextLiked) =>
                like.mutate({ post: target, liked: nextLiked })
              }
            />
          ))}
        </div>
      ) : (
        <div className="px-8 py-16 text-center">
          <h4 className="font-display text-2xl text-primary">No likes yet</h4>
          <p className="mt-2 text-sm text-secondary">
            Posts you like will show up here.
          </p>
        </div>
      )}
    </>
  );
}

/** A number that ticks up once when the data lands. Reduced motion is instant. */
function AnimatedCount({ value }: { value: number }) {
  const ref = React.useRef<HTMLSpanElement>(null);
  React.useEffect(() => {
    countUp(ref.current, value);
  }, [value]);
  return (
    <span ref={ref} className="font-sans font-semibold text-primary tabular-nums">
      {value.toLocaleString()}
    </span>
  );
}

/**
 * Requests waiting on the signed-in profile owner. Accepting is what turns the
 * requester into a follower, so the follower count refreshes with it; rejecting
 * removes the row and the requester is never told.
 */
function FollowRequestsCard({
  requests,
  respond,
}: {
  requests: User[];
  respond: ReturnType<typeof useRespondToFollowRequest>;
}) {
  return (
    <section
      aria-label="Follow requests"
      className="mx-4 mt-4 rounded-lg border border-line bg-surface p-3"
    >
      <h3 className="flex items-center gap-2 font-sans text-sm font-semibold text-primary">
        Follow requests
        <span className="grid min-w-5 place-items-center rounded-full bg-accent-solid px-1.5 font-mono text-2xs leading-5 text-on-accent">
          {requests.length}
        </span>
      </h3>
      <ul className="mt-1 divide-y divide-line">
        {requests.map((requester) => {
          const answering =
            respond.isPending && respond.variables?.requesterId === requester.id;
          return (
            <li key={requester.id} className="flex items-center gap-3 py-2.5">
              <Link
                href={`/profile/${requester.username}`}
                className="shrink-0 rounded-full focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
                aria-label={`${requester.name} profile`}
              >
                <Avatar name={requester.name} handle={requester.username} size="sm" />
              </Link>
              <div className="min-w-0 flex-1">
                <p className="truncate font-sans text-sm font-semibold text-primary">
                  {requester.name}
                </p>
                <p className="truncate font-mono text-xs text-tertiary">
                  @{requester.username}
                </p>
              </div>
              <Button
                size="sm"
                loading={answering && Boolean(respond.variables?.accept)}
                onClick={() =>
                  respond.mutate(
                    { requesterId: requester.id, accept: true },
                    {
                      onSuccess: () =>
                        notify.success(`Accepted ${requester.name}`),
                      onError: (error) =>
                        notify.error("Could not accept the request", error.message),
                    },
                  )
                }
              >
                <Check className="size-icon-xs" aria-hidden="true" />
                Accept
              </Button>
              <Button
                size="sm"
                variant="secondary"
                loading={answering && respond.variables?.accept === false}
                onClick={() =>
                  respond.mutate(
                    { requesterId: requester.id, accept: false },
                    {
                      onSuccess: () => notify.success("Request rejected"),
                      onError: (error) =>
                        notify.error("Could not reject the request", error.message),
                    },
                  )
                }
              >
                <X className="size-icon-xs" aria-hidden="true" />
                Reject
              </Button>
            </li>
          );
        })}
      </ul>
    </section>
  );
}