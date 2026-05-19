import { act, waitFor } from "@testing-library/react";
import { renderHookWithAuth } from "#/testHelpers/hooks";
import {
	type AgentSidebarFilters,
	useAgentSidebarFilters,
} from "./useAgentSidebarFilters";

describe(useAgentSidebarFilters.name, () => {
	const archivedFilters: AgentSidebarFilters = {
		archiveStatuses: ["archived"],
		groupBy: "chat_status",
		prStatuses: ["draft", "merged"],
		chatStatuses: ["unread"],
	};

	it("returns defaults for /agents", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: { path: "/agents", route: "/agents" },
			},
		);

		expect(result.current[0]).toEqual({
			archiveStatuses: ["active"],
			groupBy: "date",
			prStatuses: [],
			chatStatuses: ["unread", "read"],
		});
	});

	it("parses archived, group_by, pr_status, and chat_status from the URL", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route:
						"/agents?archived=archived&group_by=chat_status&pr_status=open,draft,closed&chat_status=unread",
				},
			},
		);

		expect(result.current[0]).toEqual({
			archiveStatuses: ["archived"],
			groupBy: "chat_status",
			prStatuses: ["draft", "open", "closed"],
			chatStatuses: ["unread"],
		});
	});

	it("parses read chat_status from the URL", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route: "/agents?chat_status=READ",
				},
			},
		);

		expect(result.current[0]).toMatchObject({ chatStatuses: ["read"] });
	});

	it("parses inclusive archive and chat status filters from the URL", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route: "/agents?archived=active,archived&chat_status=read,unread",
				},
			},
		);

		expect(result.current[0]).toMatchObject({
			archiveStatuses: ["active", "archived"],
			chatStatuses: ["unread", "read"],
		});
	});

	it("drops invalid pr_status values and canonicalizes order", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route:
						"/agents?pr_status=merged,bogus,DRAFT,merged&pr_status=open,review,closed,draft",
				},
			},
		);

		expect(result.current[0].prStatuses).toEqual([
			"draft",
			"open",
			"merged",
			"closed",
		]);
	});

	it("falls back to all chat statuses for invalid chat_status values", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route: "/agents?chat_status=bogus",
				},
			},
		);

		expect(result.current[0].chatStatuses).toEqual(["unread", "read"]);
	});

	it("falls back to date grouping for invalid group_by values", async () => {
		const { result } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route: "/agents?group_by=bogus",
				},
			},
		);

		expect(result.current[0].groupBy).toEqual("date");
	});

	it("omits default values when writing filters", async () => {
		const { result, getLocationSnapshot } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route:
						"/agents?archived=archived&group_by=chat_status&pr_status=draft&chat_status=unread",
				},
			},
		);

		act(() => {
			result.current[1]({
				archiveStatuses: ["active"],
				groupBy: "date",
				prStatuses: [],
				chatStatuses: ["unread", "read"],
			});
		});
		await waitFor(() =>
			expect(result.current[0]).toEqual({
				archiveStatuses: ["active"],
				groupBy: "date",
				prStatuses: [],
				chatStatuses: ["unread", "read"],
			}),
		);

		const { search } = getLocationSnapshot();
		expect(search.get("archived")).toEqual(null);
		expect(search.get("group_by")).toEqual(null);
		expect(search.get("pr_status")).toEqual(null);
		expect(search.get("chat_status")).toEqual(null);
	});

	it("writes inclusive archive status filters", async () => {
		const { result, getLocationSnapshot } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: { path: "/agents", route: "/agents" },
			},
		);

		act(() => {
			result.current[1]({
				archiveStatuses: ["active", "archived"],
				groupBy: "date",
				prStatuses: [],
				chatStatuses: ["unread", "read"],
			});
		});
		await waitFor(() =>
			expect(result.current[0]).toMatchObject({
				archiveStatuses: ["active", "archived"],
			}),
		);

		const { search } = getLocationSnapshot();
		expect(search.get("archived")).toEqual("active,archived");
		expect(search.get("chat_status")).toEqual(null);
	});

	it("clearAll resets the URL to the canonical default", async () => {
		const { result, getLocationSnapshot } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route:
						"/agents?archived=archived&group_by=chat_status&pr_status=draft,merged&chat_status=unread",
				},
			},
		);

		act(() => {
			result.current[2]();
		});
		await waitFor(() =>
			expect(result.current[0]).toEqual({
				archiveStatuses: ["active"],
				groupBy: "date",
				prStatuses: [],
				chatStatuses: ["unread", "read"],
			}),
		);

		const snapshot = getLocationSnapshot();
		expect(snapshot.pathname).toBe("/agents");
		expect(snapshot.search.toString()).toBe("");
	});

	it("preserves unrelated search params when writing filters", async () => {
		const { result, getLocationSnapshot } = await renderHookWithAuth(
			() => useAgentSidebarFilters(),
			{
				routingOptions: {
					path: "/agents",
					route: "/agents?tab=settings&foo=bar&archived=archived",
				},
			},
		);

		act(() => {
			result.current[1](archivedFilters);
		});
		await waitFor(() => expect(result.current[0]).toEqual(archivedFilters));

		const { search } = getLocationSnapshot();
		expect(search.get("tab")).toBe("settings");
		expect(search.get("foo")).toBe("bar");
		expect(search.get("archived")).toBe("archived");
		expect(search.get("group_by")).toBe("chat_status");
		expect(search.get("pr_status")).toBe("draft,merged");
		expect(search.get("chat_status")).toBe("unread");
	});
});
