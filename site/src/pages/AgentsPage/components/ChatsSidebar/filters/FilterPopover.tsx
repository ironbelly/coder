import { FilterIcon } from "lucide-react";
import { type FC, type ReactNode, useId, useState } from "react";
import { Button } from "#/components/Button/Button";
import { Checkbox } from "#/components/Checkbox/Checkbox";
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from "#/components/Popover/Popover";
import { RadioGroup, RadioGroupItem } from "#/components/RadioGroup/RadioGroup";
import { ScrollArea } from "#/components/ScrollArea/ScrollArea";
import { SearchField } from "#/components/SearchField/SearchField";
import { cn } from "#/utils/cn";
import {
	AGENT_ARCHIVE_STATUS_ORDER,
	AGENT_CHAT_STATUS_ORDER,
	AGENT_PR_STATUS_ORDER,
	type AgentArchiveStatusFilter,
	type AgentChatStatusFilter,
	type AgentPRStatusFilter,
	type AgentSidebarFilters,
	type AgentSidebarGroupBy,
	DEFAULT_AGENT_SIDEBAR_FILTERS,
} from "../../../hooks/useAgentSidebarFilters";

const PR_STATUS_LABELS: Record<AgentPRStatusFilter, string> = {
	draft: "Draft",
	open: "Open",
	merged: "Merged",
	closed: "Closed",
};

const GROUP_OPTIONS: readonly Readonly<{
	value: AgentSidebarGroupBy;
	label: string;
}>[] = [
	{ value: "date", label: "Date" },
	{ value: "chat_status", label: "Chat status" },
];

const CHAT_STATUS_LABELS: Record<AgentChatStatusFilter, string> = {
	unread: "Unread",
	read: "Read",
};

const ARCHIVE_STATUS_LABELS: Record<AgentArchiveStatusFilter, string> = {
	active: "Active",
	archived: "Archived",
};

const CHAT_STATUS_OPTIONS: readonly Readonly<{
	value: AgentChatStatusFilter;
	label: string;
}>[] = AGENT_CHAT_STATUS_ORDER.map((status) => ({
	value: status,
	label: CHAT_STATUS_LABELS[status],
}));

const ARCHIVE_OPTIONS: readonly Readonly<{
	value: AgentArchiveStatusFilter;
	label: string;
}>[] = AGENT_ARCHIVE_STATUS_ORDER.map((status) => ({
	value: status,
	label: ARCHIVE_STATUS_LABELS[status],
}));

interface FilterPopoverProps {
	readonly filters: AgentSidebarFilters;
	readonly onFiltersChange: (filters: AgentSidebarFilters) => void;
}

type FilterOptionRowProps = Readonly<{
	id: string;
	label: string;
	children: ReactNode;
}>;

const FilterOptionRow: FC<FilterOptionRowProps> = ({ id, label, children }) => {
	return (
		<div className="flex min-h-8 items-center gap-2 rounded-sm px-1">
			{children}
			<label
				className="flex min-h-8 flex-1 cursor-pointer items-center text-sm leading-5 text-content-primary"
				htmlFor={id}
			>
				{label}
			</label>
		</div>
	);
};

const haveSameSelections = <T extends string>(
	left: readonly T[],
	right: readonly T[],
): boolean => {
	return (
		left.length === right.length && left.every((value) => right.includes(value))
	);
};

const hasActiveFilters = (filters: AgentSidebarFilters): boolean => {
	return (
		filters.archiveStatus !== DEFAULT_AGENT_SIDEBAR_FILTERS.archiveStatus ||
		filters.groupBy !== DEFAULT_AGENT_SIDEBAR_FILTERS.groupBy ||
		filters.prStatuses.length > 0 ||
		!haveSameSelections(
			filters.chatStatuses,
			DEFAULT_AGENT_SIDEBAR_FILTERS.chatStatuses,
		)
	);
};

const FilterTrigger: FC<Readonly<{ filters: AgentSidebarFilters }>> = ({
	filters,
}) => {
	return (
		<PopoverTrigger asChild>
			<Button
				variant="subtle"
				size="icon"
				aria-label="Filter agents"
				className={cn(
					"h-7 w-7 min-w-0 justify-end rounded-none px-0 text-content-secondary hover:text-content-primary",
					hasActiveFilters(filters) && "text-content-primary",
				)}
			>
				<FilterIcon />
			</Button>
		</PopoverTrigger>
	);
};

type GroupBySectionProps = Readonly<{
	id: string;
	groupBy: AgentSidebarGroupBy;
	onGroupByChange: (value: string) => void;
}>;

const GroupBySection: FC<GroupBySectionProps> = ({
	id,
	groupBy,
	onGroupByChange,
}) => {
	return (
		<div className="border-0 border-b border-solid border-border px-4 py-3">
			<section className="space-y-2">
				<h2
					id={`${id}-group-heading`}
					className="m-0 text-xs font-semibold leading-5 text-content-secondary"
				>
					Group
				</h2>
				<RadioGroup
					aria-labelledby={`${id}-group-heading`}
					value={groupBy}
					onValueChange={onGroupByChange}
					className="gap-1"
				>
					{GROUP_OPTIONS.map((option) => {
						const optionId = `${id}-group-${option.value}`;
						return (
							<FilterOptionRow
								key={option.value}
								id={optionId}
								label={option.label}
							>
								<RadioGroupItem
									id={optionId}
									value={option.value}
									className="m-0"
								/>
							</FilterOptionRow>
						);
					})}
				</RadioGroup>
			</section>
		</div>
	);
};

type PRStatusFilterGroupProps = Readonly<{
	id: string;
	statuses: readonly AgentPRStatusFilter[];
	selectedStatuses: readonly AgentPRStatusFilter[];
	onStatusChange: (status: AgentPRStatusFilter, checked: boolean) => void;
}>;

const PRStatusFilterGroup: FC<PRStatusFilterGroupProps> = ({
	id,
	statuses,
	selectedStatuses,
	onStatusChange,
}) => {
	if (statuses.length === 0) {
		return null;
	}
	return (
		<div className="space-y-1.5">
			<h3 className="m-0 text-xs font-semibold leading-5 text-content-secondary">
				PR status
			</h3>
			<div className="space-y-0.5">
				{statuses.map((status) => {
					const checkboxId = `${id}-pr-${status}`;
					return (
						<FilterOptionRow
							key={status}
							id={checkboxId}
							label={PR_STATUS_LABELS[status]}
						>
							<Checkbox
								id={checkboxId}
								checked={selectedStatuses.includes(status)}
								onCheckedChange={(nextChecked) =>
									onStatusChange(status, nextChecked === true)
								}
								className="m-0"
							/>
						</FilterOptionRow>
					);
				})}
			</div>
		</div>
	);
};

type ChatStatusOption = Readonly<{
	value: AgentChatStatusFilter;
	label: string;
}>;

type ChatStatusFilterGroupProps = Readonly<{
	id: string;
	options: readonly ChatStatusOption[];
	selectedStatuses: readonly AgentChatStatusFilter[];
	onStatusChange: (status: AgentChatStatusFilter, checked: boolean) => void;
}>;

const ChatStatusFilterGroup: FC<ChatStatusFilterGroupProps> = ({
	id,
	options,
	selectedStatuses,
	onStatusChange,
}) => {
	if (options.length === 0) {
		return null;
	}
	return (
		<div className="space-y-1.5">
			<h3 className="m-0 text-xs font-semibold leading-5 text-content-secondary">
				Chat status
			</h3>
			<div className="space-y-0.5">
				{options.map((option) => {
					const optionId = `${id}-chat-status-${option.value}`;
					return (
						<FilterOptionRow
							key={option.value}
							id={optionId}
							label={option.label}
						>
							<Checkbox
								id={optionId}
								checked={selectedStatuses.includes(option.value)}
								onCheckedChange={(nextChecked) =>
									onStatusChange(option.value, nextChecked === true)
								}
								className="m-0"
							/>
						</FilterOptionRow>
					);
				})}
			</div>
		</div>
	);
};

type ArchiveStatusOption = Readonly<{
	value: AgentArchiveStatusFilter;
	label: string;
}>;

type ArchiveStatusFilterGroupProps = Readonly<{
	id: string;
	options: readonly ArchiveStatusOption[];
	archiveStatus: AgentArchiveStatusFilter;
	onArchiveStatusChange: (value: string) => void;
}>;

const ArchiveStatusFilterGroup: FC<ArchiveStatusFilterGroupProps> = ({
	id,
	options,
	archiveStatus,
	onArchiveStatusChange,
}) => {
	if (options.length === 0) {
		return null;
	}
	return (
		<div className="space-y-1.5">
			<h3
				id={`${id}-archive-heading`}
				className="m-0 text-xs font-semibold leading-5 text-content-secondary"
			>
				Archive status
			</h3>
			<RadioGroup
				aria-labelledby={`${id}-archive-heading`}
				value={archiveStatus}
				onValueChange={onArchiveStatusChange}
				className="gap-0.5"
			>
				{options.map((option) => {
					const optionId = `${id}-archive-${option.value}`;
					return (
						<FilterOptionRow
							key={option.value}
							id={optionId}
							label={option.label}
						>
							<RadioGroupItem
								id={optionId}
								value={option.value}
								className="m-0"
							/>
						</FilterOptionRow>
					);
				})}
			</RadioGroup>
		</div>
	);
};

type FilterOptionsSectionProps = Readonly<{
	id: string;
	optionSearch: string;
	onOptionSearchChange: (value: string) => void;
	stagedFilters: AgentSidebarFilters;
	visiblePRStatuses: readonly AgentPRStatusFilter[];
	visibleChatStatusOptions: readonly ChatStatusOption[];
	visibleArchiveOptions: readonly ArchiveStatusOption[];
	showFilterOptions: boolean;
	onPRStatusChange: (status: AgentPRStatusFilter, checked: boolean) => void;
	onChatStatusChange: (status: AgentChatStatusFilter, checked: boolean) => void;
	onArchiveStatusChange: (value: string) => void;
}>;

const FilterOptionsSection: FC<FilterOptionsSectionProps> = ({
	id,
	optionSearch,
	onOptionSearchChange,
	stagedFilters,
	visiblePRStatuses,
	visibleChatStatusOptions,
	visibleArchiveOptions,
	showFilterOptions,
	onPRStatusChange,
	onChatStatusChange,
	onArchiveStatusChange,
}) => {
	return (
		<div className="px-4 py-3">
			<section>
				<h2 className="m-0 text-xs font-semibold leading-5 text-content-secondary">
					Filter by
				</h2>
				<SearchField
					value={optionSearch}
					onChange={onOptionSearchChange}
					placeholder="Search filters..."
					aria-label="Search filters"
					className="mt-2 h-9 [&_input]:h-9 [&_input]:text-xs [&_svg]:size-4"
				/>
				<ScrollArea
					className="mt-3 h-[240px] [&_[data-radix-scroll-area-viewport]>div]:!block"
					scrollBarClassName="w-1.5"
					viewportClassName="pr-3"
				>
					<div className="space-y-4">
						<PRStatusFilterGroup
							id={id}
							statuses={visiblePRStatuses}
							selectedStatuses={stagedFilters.prStatuses}
							onStatusChange={onPRStatusChange}
						/>
						<ChatStatusFilterGroup
							id={id}
							options={visibleChatStatusOptions}
							selectedStatuses={stagedFilters.chatStatuses}
							onStatusChange={onChatStatusChange}
						/>
						<ArchiveStatusFilterGroup
							id={id}
							options={visibleArchiveOptions}
							archiveStatus={stagedFilters.archiveStatus}
							onArchiveStatusChange={onArchiveStatusChange}
						/>
						{!showFilterOptions && (
							<p className="m-0 py-5 text-sm text-content-secondary">
								No filters found
							</p>
						)}
					</div>
				</ScrollArea>
			</section>
		</div>
	);
};

type FilterPopoverFooterProps = Readonly<{
	onClearFilters: () => void;
	onApplyFilters: () => void;
}>;

const FilterPopoverFooter: FC<FilterPopoverFooterProps> = ({
	onClearFilters,
	onApplyFilters,
}) => {
	return (
		<div className="flex items-center justify-between gap-2 border-0 border-t border-solid border-border px-4 py-3">
			<Button
				variant="subtle"
				size="sm"
				onClick={onClearFilters}
				className="h-8 min-w-0 px-0 text-xs"
			>
				Clear all
			</Button>
			<Button
				variant="default"
				size="sm"
				onClick={onApplyFilters}
				className="h-8 min-w-[64px] px-3 text-xs"
			>
				Apply
			</Button>
		</div>
	);
};

export const FilterPopover: FC<FilterPopoverProps> = ({
	filters,
	onFiltersChange,
}) => {
	const id = useId();
	const [open, setOpen] = useState(false);
	const [stagedFilters, setStagedFilters] =
		useState<AgentSidebarFilters>(filters);
	const [optionSearch, setOptionSearch] = useState("");

	const handleOpenChange = (nextOpen: boolean) => {
		if (nextOpen) {
			setStagedFilters(filters);
			setOptionSearch("");
		}
		setOpen(nextOpen);
	};

	const normalizedOptionSearch = optionSearch.trim().toLowerCase();
	const matchesOption = (...labels: readonly string[]) => {
		return (
			normalizedOptionSearch === "" ||
			labels.some((label) =>
				label.toLowerCase().includes(normalizedOptionSearch),
			)
		);
	};

	const visiblePRStatuses = AGENT_PR_STATUS_ORDER.filter((status) =>
		matchesOption("PR status", PR_STATUS_LABELS[status]),
	);
	const visibleChatStatusOptions = CHAT_STATUS_OPTIONS.filter((option) =>
		matchesOption("Chat status", option.label),
	);
	const visibleArchiveOptions = ARCHIVE_OPTIONS.filter((option) =>
		matchesOption("Archive status", option.label),
	);
	const showFilterOptions =
		visiblePRStatuses.length > 0 ||
		visibleChatStatusOptions.length > 0 ||
		visibleArchiveOptions.length > 0;

	const setGroupBy = (value: string) => {
		if (value !== "date" && value !== "chat_status") {
			return;
		}
		const groupBy: AgentSidebarGroupBy = value;
		setStagedFilters({ ...stagedFilters, groupBy });
	};

	const setPRStatus = (status: AgentPRStatusFilter, checked: boolean) => {
		const selected = new Set(stagedFilters.prStatuses);
		if (checked) {
			selected.add(status);
		} else {
			selected.delete(status);
		}
		setStagedFilters({
			...stagedFilters,
			prStatuses: AGENT_PR_STATUS_ORDER.filter((value) => selected.has(value)),
		});
	};

	const setChatStatus = (status: AgentChatStatusFilter, checked: boolean) => {
		const selected = new Set(stagedFilters.chatStatuses);
		if (checked) {
			selected.add(status);
		} else {
			selected.delete(status);
		}
		if (selected.size === 0) {
			return;
		}
		setStagedFilters({
			...stagedFilters,
			chatStatuses: AGENT_CHAT_STATUS_ORDER.filter((value) =>
				selected.has(value),
			),
		});
	};

	const setArchiveStatus = (value: string) => {
		if (value !== "active" && value !== "archived") {
			return;
		}
		setStagedFilters({ ...stagedFilters, archiveStatus: value });
	};

	const applyFilters = () => {
		onFiltersChange(stagedFilters);
		setOpen(false);
	};

	const clearFilters = () => {
		setStagedFilters(DEFAULT_AGENT_SIDEBAR_FILTERS);
		setOptionSearch("");
	};

	return (
		<Popover open={open} onOpenChange={handleOpenChange}>
			<FilterTrigger filters={filters} />
			<PopoverContent
				align="end"
				aria-label="Filter agents"
				role="dialog"
				className="mobile-full-width-dropdown mobile-full-width-dropdown-top-below-header w-64 overflow-hidden p-0 text-sm"
			>
				<GroupBySection
					id={id}
					groupBy={stagedFilters.groupBy}
					onGroupByChange={setGroupBy}
				/>
				<FilterOptionsSection
					id={id}
					optionSearch={optionSearch}
					onOptionSearchChange={setOptionSearch}
					stagedFilters={stagedFilters}
					visiblePRStatuses={visiblePRStatuses}
					visibleChatStatusOptions={visibleChatStatusOptions}
					visibleArchiveOptions={visibleArchiveOptions}
					showFilterOptions={showFilterOptions}
					onPRStatusChange={setPRStatus}
					onChatStatusChange={setChatStatus}
					onArchiveStatusChange={setArchiveStatus}
				/>
				<FilterPopoverFooter
					onClearFilters={clearFilters}
					onApplyFilters={applyFilters}
				/>
			</PopoverContent>
		</Popover>
	);
};
