"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Lock, PenLine, Search, UserRound, UsersRound } from "lucide-react";
import { cn } from "@/lib/utils";
import { notify } from "@/lib/toast";
import { useUserSearch } from "@/lib/hooks/use-user-search";
import { useStartConversation } from "@/lib/hooks/use-chat";
import { useFollowRelations, useFollowingUsers } from "@/lib/hooks/use-profile";
import { useSession } from "@/lib/providers/session-provider";
import type { FollowRelation, User } from "@/lib/types";
import { Avatar } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";

/**
 * Start a message with anyone the rules allow.
 *
 * With no search the list is the people this account follows, which is who a
 * conversation usually starts with. Searching opens every account, private or
 * public: a private row is shown but disabled until one side follows the other,
 * the same rule the gateway enforces on createConversation. A stranger who is
 * allowed through starts in the recipient's requests tab instead of the inbox.
 */
export function NewMessageDialog({ trigger }: { trigger?: React.ReactNode }) {
  const router = useRouter();
  const { user } = useSession();
  const [open, setOpen] = React.useState(false);
  const [query, setQuery] = React.useState("");
  const [debounced, setDebounced] = React.useState("");
  const start = useStartConversation();

  React.useEffect(() => {
    const timer = setTimeout(() => setDebounced(query.trim()), 250);
    return () => clearTimeout(timer);
  }, [query]);

  const following = useFollowingUsers(user?.id);
  const { people, isSearching } = useUserSearch(debounced);
  const searching = debounced.length > 0;

  const candidates = React.useMemo(() => {
    const rows = (searching ? people : (following.data ?? [])).filter(
      (person) => person.id !== user?.id,
    );
    // The following list is already deduplicated by the server; search is not.
    return Array.from(new Map(rows.map((person) => [person.id, person])).values());
  }, [searching, people, following.data, user?.id]);

  const relations = useFollowRelations(
    React.useMemo(() => candidates.map((person) => person.id), [candidates]),
  );
  const relationById = React.useMemo(
    () => new Map((relations.data ?? []).map((row) => [row.userId, row])),
    [relations.data],
  );

  const pick = (person: User) => {
    start.mutate(person.id, {
      onSuccess: (conversation) => {
        setOpen(false);
        setQuery("");
        setDebounced("");
        router.push(`/messages/${conversation.id}`);
      },
      onError: (error) =>
        notify.error(`Could not message ${person.name}`, error.message),
    });
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) {
          setQuery("");
          setDebounced("");
        }
      }}
    >
      <DialogTrigger asChild>
        {trigger ?? (
          <Button
            variant="secondary"
            size="sm"
            className="shrink-0"
            aria-label="New message"
          >
            <PenLine className="size-icon-xs" aria-hidden="true" />
            <span className="hidden sm:inline" aria-hidden="true">
              New message
            </span>
          </Button>
        )}
      </DialogTrigger>

      <DialogContent aria-describedby="new-message-description">
        <div className="sticky top-0 z-[1] flex h-[var(--layout-topbar)] items-center border-b border-line bg-page/90 px-4 backdrop-blur-xl">
          <DialogTitle>New message</DialogTitle>
        </div>
        <DialogDescription id="new-message-description" className="sr-only">
          Search for any account by name or handle, or pick someone you follow.
        </DialogDescription>

        <div className="px-4 py-3">
          <div className="relative">
            <Search
              className="pointer-events-none absolute left-4 top-1/2 size-icon-xs -translate-y-1/2 text-tertiary"
              aria-hidden="true"
            />
            <label htmlFor="message-people-search" className="sr-only">
              Search people
            </label>
            <input
              id="message-people-search"
              autoFocus
              type="text"
              autoComplete="off"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="Search all accounts"
              maxLength={100}
              className="h-11 w-full rounded-full border border-line bg-inset pl-11 pr-4 text-sm text-primary placeholder:text-tertiary focus-visible:border-accent focus-visible:bg-page focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-ring"
            />
          </div>
        </div>

        <div className="max-h-[50dvh] overflow-y-auto border-t border-line">
          {!searching && (following.isLoading || relations.isLoading) ? (
            <div className="space-y-2 p-4" aria-hidden="true">
              <div className="sf-skeleton h-12 rounded-lg" />
              <div className="sf-skeleton h-12 rounded-lg" />
            </div>
          ) : searching && isSearching && candidates.length === 0 ? (
            <div className="space-y-2 p-4" aria-hidden="true">
              <div className="sf-skeleton h-12 rounded-lg" />
              <div className="sf-skeleton h-12 rounded-lg" />
            </div>
          ) : candidates.length === 0 ? (
            <div className="px-8 py-10 text-center">
              {searching ? (
                <p className="text-sm text-secondary">
                  No accounts match &ldquo;{debounced}&rdquo;.
                </p>
              ) : (
                <>
                  <UsersRound
                    className="mx-auto size-icon-lg text-tertiary"
                    aria-hidden="true"
                  />
                  <p className="mt-2 text-sm text-secondary">
                    Follow someone, or search for any account above, to start a
                    conversation.
                  </p>
                </>
              )}
            </div>
          ) : (
            <>
              <p className="px-4 pt-3 pb-1 font-mono text-2xs uppercase tracking-mono text-tertiary">
                {searching ? "All accounts" : "People you follow"}
              </p>
              <ul>
                {candidates.map((person) => (
                  <PersonRow
                    key={person.id}
                    person={person}
                    relation={relationById.get(person.id)}
                    busy={start.isPending}
                    onPick={() => pick(person)}
                  />
                ))}
              </ul>
            </>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}

/**
 * One pickable account. A private account is only reachable when one side
 * already follows the other, so that row explains itself instead of opening a
 * thread the gateway will refuse.
 */
function PersonRow({
  person,
  relation,
  busy,
  onPick,
}: {
  person: User;
  relation: FollowRelation | undefined;
  busy: boolean;
  onPick: () => void;
}) {
  const connected = Boolean(relation?.isFollowing || relation?.followsViewer);
  const pending = Boolean(relation?.isRequested);
  // A sent request leaves the thread open from this list, even though the
  // account stays private until it is answered.
  const blocked = !person.isPublic && !connected && !pending;
  const asRequest = !blocked && !connected;

  return (
    <li>
      <button
        type="button"
        onClick={onPick}
        disabled={blocked || busy}
        aria-label={
          blocked
            ? `${person.name} is private. You cannot message a private account.`
            : `Message ${person.name}`
        }
        className={cn(
          "flex w-full items-center gap-3 border-b border-line px-4 py-3 text-left",
          "transition-colors hover:bg-hover focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
          "disabled:cursor-not-allowed disabled:opacity-60",
        )}
      >
        <Avatar name={person.name} handle={person.username} size="md" />
        <span className="min-w-0 flex-1">
          <span className="flex items-center gap-1.5">
            <span className="truncate font-sans text-base font-semibold text-primary">
              {person.name}
            </span>
            {!person.isPublic ? (
              <Lock
                className="size-3 shrink-0 text-tertiary"
                aria-label="Private account"
              />
            ) : null}
          </span>
          <span className="block truncate font-mono text-xs text-tertiary">
            @{person.username}
          </span>
        </span>
        <span
          className={cn(
            "shrink-0 text-xs font-semibold",
            blocked ? "text-tertiary" : "text-accent",
          )}
        >
          {blocked
            ? "Private"
            : pending
              ? "Requested"
              : asRequest
                ? "Request"
                : "Message"}
        </span>
      </button>
    </li>
  );
}

/** Kept for callers that only need the round icon button. */
export function NewMessageButton() {
  return <NewMessageDialog />;
}
