import { act, waitFor } from "@testing-library/react";
import { renderHookWithAuth } from "#/testHelpers/hooks";
import {
	type AgentSidebarFilters,
	useAgentSidebarFilters,
} from "./useAgentSidebarFilters";

const defaultFilters: AgentSidebarFilters = {
	archiveStatus: "active",
	groupBy: "date",
	prStatuses: [],
	chatStatuses: ["unread", "read"],
};

const archivedFilters: AgentSidebarFilters = {
	archiveStatus: "archived",
	groupBy: "chat_status",
	prStatuses: ["draft", "merged"],
	chatStatuses: ["unread"],
};

const renderFilters = (route = "/agents") => {
	return renderHookWithAuth(() => useAgentSidebarFilters(), {
		routingOptions: { path: "/agents", route },
	});
};

describe(useAgentSidebarFilters.name, () => {
	it.each<{
		name: string;
		route: string;
		expected: AgentSidebarFilters;
	}>([
		{
			name: "returns defaults for /agents",
			route: "/agents",
			expected: defaultFilters,
		},
		{
			name: "parses archived, group_by, pr_status, and chat_status",
			route:
				"/agents?archived=archived&group_by=chat_status&pr_status=open,draft,closed&chat_status=unread",
			expected: {
				archiveStatus: "archived",
				groupBy: "chat_status",
				prStatuses: ["draft", "open", "closed"],
				chatStatuses: ["unread"],
			},
		},
		{
			name: "parses read chat_status",
			route: "/agents?chat_status=READ",
			expected: { ...defaultFilters, chatStatuses: ["read"] },
		},
		{
			name: "defaults archive when multiple archive values are present",
			route: "/agents?archived=active,archived&chat_status=read,unread",
			expected: defaultFilters,
		},
		{
			name: "drops invalid pr_status values and canonicalizes order",
			route:
				"/agents?pr_status=merged,bogus,DRAFT,merged&pr_status=open,review,closed,draft",
			expected: {
				...defaultFilters,
				prStatuses: ["draft", "open", "merged", "closed"],
			},
		},
		{
			name: "falls back to all chat statuses for invalid chat_status values",
			route: "/agents?chat_status=bogus",
			expected: defaultFilters,
		},
		{
			name: "falls back to date grouping for invalid group_by values",
			route: "/agents?group_by=bogus",
			expected: defaultFilters,
		},
	])("$name", async ({ route, expected }) => {
		const { result } = await renderFilters(route);
		expect(result.current[0]).toEqual(expected);
	});

	it("omits default values when writing filters", async () => {
		const { result, getLocationSnapshot } = await renderFilters(
			"/agents?archived=archived&group_by=chat_status&pr_status=draft&chat_status=unread",
		);

		act(() => {
			result.current[1](defaultFilters);
		});
		await waitFor(() => expect(result.current[0]).toEqual(defaultFilters));

		const { search } = getLocationSnapshot();
		expect(search.get("archived")).toEqual(null);
		expect(search.get("group_by")).toEqual(null);
		expect(search.get("pr_status")).toEqual(null);
		expect(search.get("chat_status")).toEqual(null);
	});

	it("writes archived status filter", async () => {
		const { result, getLocationSnapshot } = await renderFilters();

		act(() => {
			result.current[1]({ ...defaultFilters, archiveStatus: "archived" });
		});
		await waitFor(() =>
			expect(result.current[0]).toMatchObject({
				archiveStatus: "archived",
			}),
		);

		const { search } = getLocationSnapshot();
		expect(search.get("archived")).toEqual("archived");
		expect(search.get("chat_status")).toEqual(null);
	});

	it("preserves unrelated search params when writing filters", async () => {
		const { result, getLocationSnapshot } = await renderFilters(
			"/agents?tab=settings&foo=bar&archived=archived",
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
