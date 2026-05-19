import { useSearchParams } from "react-router";
import {
	CHAT_LIST_PR_STATUS_ORDER,
	type ChatListPRStatusFilter,
	type ChatListStatusFilter,
	canonicalizeChatListPRStatuses,
} from "#/api/queries/chats";

export const AGENT_ARCHIVE_STATUS_ORDER = ["active", "archived"] as const;
export const AGENT_CHAT_STATUS_ORDER = [
	"unread",
	"read",
] as const satisfies readonly ChatListStatusFilter[];
export const AGENT_PR_STATUS_ORDER = CHAT_LIST_PR_STATUS_ORDER;

export type AgentArchiveStatusFilter =
	(typeof AGENT_ARCHIVE_STATUS_ORDER)[number];
export type AgentChatStatusFilter = ChatListStatusFilter;
export type AgentPRStatusFilter = ChatListPRStatusFilter;
export type AgentSidebarGroupBy = "date" | "chat_status";

export type AgentSidebarFilters = Readonly<{
	archiveStatuses: readonly AgentArchiveStatusFilter[];
	groupBy: AgentSidebarGroupBy;
	prStatuses: readonly AgentPRStatusFilter[];
	chatStatuses: readonly AgentChatStatusFilter[];
}>;

type UseAgentSidebarFiltersResult = readonly [
	filters: AgentSidebarFilters,
	setFilters: (next: AgentSidebarFilters) => void,
	clearFilters: () => void,
];

export const DEFAULT_AGENT_SIDEBAR_FILTERS: AgentSidebarFilters = {
	archiveStatuses: ["active"],
	groupBy: "date",
	prStatuses: [],
	chatStatuses: AGENT_CHAT_STATUS_ORDER,
};

const agentArchiveStatusSet = new Set<AgentArchiveStatusFilter>(
	AGENT_ARCHIVE_STATUS_ORDER,
);
const agentChatStatusSet = new Set<AgentChatStatusFilter>(
	AGENT_CHAT_STATUS_ORDER,
);
const isAgentArchiveStatusFilter = (
	value: string,
): value is AgentArchiveStatusFilter => {
	return agentArchiveStatusSet.has(value as AgentArchiveStatusFilter);
};

const isAgentChatStatusFilter = (
	value: string,
): value is AgentChatStatusFilter => {
	return agentChatStatusSet.has(value as AgentChatStatusFilter);
};

const canonicalizeArchiveStatuses = (
	values: Iterable<string>,
): readonly AgentArchiveStatusFilter[] => {
	const selected = new Set<AgentArchiveStatusFilter>();
	for (const value of values) {
		if (isAgentArchiveStatusFilter(value)) {
			selected.add(value);
		}
	}
	return AGENT_ARCHIVE_STATUS_ORDER.filter((status) => selected.has(status));
};

const canonicalizeChatStatuses = (
	values: Iterable<string>,
): readonly AgentChatStatusFilter[] => {
	const selected = new Set<AgentChatStatusFilter>();
	for (const value of values) {
		if (isAgentChatStatusFilter(value)) {
			selected.add(value);
		}
	}
	return AGENT_CHAT_STATUS_ORDER.filter((status) => selected.has(status));
};

const canonicalizePRStatuses = (
	values: Iterable<string>,
): readonly AgentPRStatusFilter[] => {
	return canonicalizeChatListPRStatuses(values);
};

const parseParamValues = (
	searchParams: URLSearchParams,
	param: string,
): readonly string[] => {
	return searchParams
		.getAll(param)
		.flatMap((value) => value.split(","))
		.map((value) => value.trim().toLowerCase())
		.filter(Boolean);
};

const parseArchiveStatuses = (
	searchParams: URLSearchParams,
): readonly AgentArchiveStatusFilter[] => {
	const statuses = canonicalizeArchiveStatuses(
		parseParamValues(searchParams, "archived"),
	);
	return statuses.length > 0
		? statuses
		: DEFAULT_AGENT_SIDEBAR_FILTERS.archiveStatuses;
};

const parsePRStatuses = (
	searchParams: URLSearchParams,
): readonly AgentPRStatusFilter[] => {
	return canonicalizePRStatuses(parseParamValues(searchParams, "pr_status"));
};

const parseChatStatuses = (
	searchParams: URLSearchParams,
): readonly AgentChatStatusFilter[] => {
	const statuses = canonicalizeChatStatuses(
		parseParamValues(searchParams, "chat_status"),
	);
	return statuses.length > 0
		? statuses
		: DEFAULT_AGENT_SIDEBAR_FILTERS.chatStatuses;
};

const clearSidebarFilterParams = (searchParams: URLSearchParams) => {
	searchParams.delete("archived");
	searchParams.delete("group_by");
	searchParams.delete("pr_status");
	searchParams.delete("chat_status");
};

const writeSidebarFilters = (
	searchParams: URLSearchParams,
	filters: AgentSidebarFilters,
) => {
	clearSidebarFilterParams(searchParams);

	const archiveStatuses = canonicalizeArchiveStatuses(filters.archiveStatuses);
	if (archiveStatuses.length === 1 && archiveStatuses[0] === "archived") {
		searchParams.set("archived", "archived");
	} else if (archiveStatuses.length === AGENT_ARCHIVE_STATUS_ORDER.length) {
		searchParams.set("archived", archiveStatuses.join(","));
	}

	if (filters.groupBy === "chat_status") {
		searchParams.set("group_by", "chat_status");
	}

	const prStatuses = canonicalizePRStatuses(filters.prStatuses);
	if (prStatuses.length > 0) {
		searchParams.set("pr_status", prStatuses.join(","));
	}

	const chatStatuses = canonicalizeChatStatuses(filters.chatStatuses);
	if (chatStatuses.length === 1) {
		searchParams.set("chat_status", chatStatuses[0]);
	}
};

export const useAgentSidebarFilters = (): UseAgentSidebarFiltersResult => {
	const [searchParams, setSearchParams] = useSearchParams();

	const filters: AgentSidebarFilters = {
		archiveStatuses: parseArchiveStatuses(searchParams),
		groupBy:
			searchParams.get("group_by") === "chat_status"
				? "chat_status"
				: DEFAULT_AGENT_SIDEBAR_FILTERS.groupBy,
		prStatuses: parsePRStatuses(searchParams),
		chatStatuses: parseChatStatuses(searchParams),
	};

	const setFilters = (next: AgentSidebarFilters) => {
		setSearchParams(
			(prev) => {
				const updated = new URLSearchParams(prev);
				writeSidebarFilters(updated, next);
				return updated;
			},
			{ replace: true },
		);
	};

	const clearFilters = () => {
		setSearchParams(
			(prev) => {
				const updated = new URLSearchParams(prev);
				clearSidebarFilterParams(updated);
				return updated;
			},
			{ replace: true },
		);
	};

	return [filters, setFilters, clearFilters];
};
