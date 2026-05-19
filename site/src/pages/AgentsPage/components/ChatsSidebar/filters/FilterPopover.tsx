import { FilterIcon } from "lucide-react";
import { type FC, useId, useState } from "react";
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

const SECTION_HEADING_CLASS =
	"m-0 text-xs font-semibold leading-5 text-content-secondary";
const OPTION_ROW_CLASS = "flex min-h-8 items-center gap-2 rounded-sm px-1";
const OPTION_LABEL_CLASS =
	"flex min-h-8 flex-1 cursor-pointer items-center text-sm leading-5 text-content-primary";

interface FilterPopoverProps {
	readonly filters: AgentSidebarFilters;
	readonly onFiltersChange: (filters: AgentSidebarFilters) => void;
}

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
		!haveSameSelections(
			filters.archiveStatuses,
			DEFAULT_AGENT_SIDEBAR_FILTERS.archiveStatuses,
		) ||
		filters.groupBy !== DEFAULT_AGENT_SIDEBAR_FILTERS.groupBy ||
		filters.prStatuses.length > 0 ||
		!haveSameSelections(
			filters.chatStatuses,
			DEFAULT_AGENT_SIDEBAR_FILTERS.chatStatuses,
		)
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

	const setArchived = (status: AgentArchiveStatusFilter, checked: boolean) => {
		const selected = new Set(stagedFilters.archiveStatuses);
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
			archiveStatuses: AGENT_ARCHIVE_STATUS_ORDER.filter((value) =>
				selected.has(value),
			),
		});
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
			<PopoverContent
				align="end"
				aria-label="Filter agents"
				role="dialog"
				className="mobile-full-width-dropdown mobile-full-width-dropdown-top-below-header w-64 overflow-hidden p-0 text-sm"
			>
				<div className="border-0 border-b border-solid border-border px-4 py-3">
					<section className="space-y-2">
						<h2 id={`${id}-group-heading`} className={SECTION_HEADING_CLASS}>
							Group
						</h2>
						<RadioGroup
							aria-labelledby={`${id}-group-heading`}
							value={stagedFilters.groupBy}
							onValueChange={setGroupBy}
							className="gap-1"
						>
							{GROUP_OPTIONS.map((option) => {
								const optionId = `${id}-group-${option.value}`;
								return (
									<div key={option.value} className={OPTION_ROW_CLASS}>
										<RadioGroupItem
											id={optionId}
											value={option.value}
											className="m-0"
										/>
										<label className={OPTION_LABEL_CLASS} htmlFor={optionId}>
											{option.label}
										</label>
									</div>
								);
							})}
						</RadioGroup>
					</section>
				</div>

				<div className="px-4 py-3">
					<section>
						<h2 className={SECTION_HEADING_CLASS}>Filter by</h2>
						<SearchField
							value={optionSearch}
							onChange={setOptionSearch}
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
								{visiblePRStatuses.length > 0 && (
									<div className="space-y-1.5">
										<h3 className={SECTION_HEADING_CLASS}>PR status</h3>
										<div className="space-y-0.5">
											{visiblePRStatuses.map((status) => {
												const checked =
													stagedFilters.prStatuses.includes(status);
												const checkboxId = `${id}-pr-${status}`;
												return (
													<div key={status} className={OPTION_ROW_CLASS}>
														<Checkbox
															id={checkboxId}
															checked={checked}
															onCheckedChange={(nextChecked) =>
																setPRStatus(status, nextChecked === true)
															}
															className="m-0"
														/>
														<label
															htmlFor={checkboxId}
															className={OPTION_LABEL_CLASS}
														>
															{PR_STATUS_LABELS[status]}
														</label>
													</div>
												);
											})}
										</div>
									</div>
								)}

								{visibleChatStatusOptions.length > 0 && (
									<div className="space-y-1.5">
										<h3 className={SECTION_HEADING_CLASS}>Chat status</h3>
										<div className="space-y-0.5">
											{visibleChatStatusOptions.map((option) => {
												const optionId = `${id}-chat-status-${option.value}`;
												return (
													<div key={option.value} className={OPTION_ROW_CLASS}>
														<Checkbox
															id={optionId}
															checked={stagedFilters.chatStatuses.includes(
																option.value,
															)}
															onCheckedChange={(nextChecked) =>
																setChatStatus(
																	option.value,
																	nextChecked === true,
																)
															}
															className="m-0"
														/>
														<label
															htmlFor={optionId}
															className={OPTION_LABEL_CLASS}
														>
															{option.label}
														</label>
													</div>
												);
											})}
										</div>
									</div>
								)}

								{visibleArchiveOptions.length > 0 && (
									<div className="space-y-1.5">
										<h3 className={SECTION_HEADING_CLASS}>Archive status</h3>
										<div className="space-y-0.5">
											{visibleArchiveOptions.map((option) => {
												const optionId = `${id}-archive-${option.value}`;
												return (
													<div key={option.value} className={OPTION_ROW_CLASS}>
														<Checkbox
															id={optionId}
															checked={stagedFilters.archiveStatuses.includes(
																option.value,
															)}
															onCheckedChange={(nextChecked) =>
																setArchived(option.value, nextChecked === true)
															}
															className="m-0"
														/>
														<label
															htmlFor={optionId}
															className={OPTION_LABEL_CLASS}
														>
															{option.label}
														</label>
													</div>
												);
											})}
										</div>
									</div>
								)}

								{!showFilterOptions && (
									<p className="m-0 py-5 text-sm text-content-secondary">
										No filters found
									</p>
								)}
							</div>
						</ScrollArea>
					</section>
				</div>

				<div className="flex items-center justify-between gap-2 border-0 border-t border-solid border-border px-4 py-3">
					<Button
						variant="subtle"
						size="sm"
						onClick={clearFilters}
						className="h-8 min-w-0 px-0 text-xs"
					>
						Clear all
					</Button>
					<Button
						variant="default"
						size="sm"
						onClick={applyFilters}
						className="h-8 min-w-[64px] px-3 text-xs"
					>
						Apply
					</Button>
				</div>
			</PopoverContent>
		</Popover>
	);
};
