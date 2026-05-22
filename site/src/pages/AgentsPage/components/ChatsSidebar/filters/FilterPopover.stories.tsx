import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, fn, userEvent, waitFor, within } from "storybook/test";
import {
	type AgentSidebarFilters,
	DEFAULT_AGENT_SIDEBAR_FILTERS,
} from "../../../hooks/useAgentSidebarFilters";
import { FilterPopover } from "./FilterPopover";

const meta: Meta<typeof FilterPopover> = {
	title: "pages/AgentsPage/FilterPopover",
	component: FilterPopover,
	args: {
		filters: DEFAULT_AGENT_SIDEBAR_FILTERS,
		onFiltersChange: fn(),
	},
	render: (args) => {
		const [filters, setFilters] = useState(args.filters);
		return (
			<FilterPopover
				filters={filters}
				onFiltersChange={(nextFilters) => {
					setFilters(nextFilters);
					args.onFiltersChange(nextFilters);
				}}
			/>
		);
	},
};

export default meta;
type Story = StoryObj<typeof FilterPopover>;

export const AppliesStagedFilters: Story = {
	args: {
		onFiltersChange: fn(),
	},
	play: async ({ args, canvasElement }) => {
		const canvas = within(canvasElement);
		const body = within(document.body);

		await userEvent.click(
			canvas.getByRole("button", { name: "Filter agents" }),
		);
		const dialog = await body.findByRole("dialog", { name: "Filter agents" });
		await userEvent.click(
			within(dialog).getByRole("radio", { name: "Chat status" }),
		);
		await userEvent.click(
			within(dialog).getByRole("checkbox", { name: "Draft" }),
		);
		await userEvent.click(
			within(dialog).getByRole("checkbox", { name: "Read" }),
		);

		expect(args.onFiltersChange).not.toHaveBeenCalled();

		await userEvent.click(
			within(dialog).getByRole("button", { name: "Apply" }),
		);

		await expect(args.onFiltersChange).toHaveBeenCalledWith({
			archiveStatus: "active",
			groupBy: "chat_status",
			prStatuses: ["draft"],
			chatStatuses: ["unread"],
		});
		await waitFor(() => {
			expect(
				body.queryByRole("dialog", { name: "Filter agents" }),
			).not.toBeInTheDocument();
		});
	},
};

export const ClearAllResetsFilters: Story = {
	args: {
		filters: {
			archiveStatus: "archived",
			groupBy: "chat_status",
			prStatuses: ["draft", "open"],
			chatStatuses: ["unread"],
		} satisfies AgentSidebarFilters,
		onFiltersChange: fn(),
	},
	play: async ({ args, canvasElement }) => {
		const canvas = within(canvasElement);
		const body = within(document.body);

		await userEvent.click(
			canvas.getByRole("button", { name: "Filter agents" }),
		);
		const dialog = await body.findByRole("dialog", { name: "Filter agents" });
		await userEvent.click(
			within(dialog).getByRole("button", { name: "Clear all" }),
		);

		expect(within(dialog).getByRole("radio", { name: "Date" })).toBeChecked();
		expect(within(dialog).getByRole("radio", { name: "Active" })).toBeChecked();
		expect(
			within(dialog).getByRole("radio", { name: "Archived" }),
		).not.toBeChecked();
		expect(
			within(dialog).getByRole("checkbox", { name: "Draft" }),
		).not.toBeChecked();
		expect(
			within(dialog).getByRole("checkbox", { name: "Open" }),
		).not.toBeChecked();
		expect(
			within(dialog).getByRole("checkbox", { name: "Unread" }),
		).toBeChecked();
		expect(
			within(dialog).getByRole("checkbox", { name: "Read" }),
		).toBeChecked();
		expect(args.onFiltersChange).not.toHaveBeenCalled();

		await userEvent.click(
			within(dialog).getByRole("button", { name: "Apply" }),
		);

		await expect(args.onFiltersChange).toHaveBeenCalledWith(
			DEFAULT_AGENT_SIDEBAR_FILTERS,
		);
	},
};

export const KeepsOneChatStatusSelected: Story = {
	args: {
		filters: {
			archiveStatus: "active",
			groupBy: "date",
			prStatuses: [],
			chatStatuses: ["unread"],
		} satisfies AgentSidebarFilters,
		onFiltersChange: fn(),
	},
	play: async ({ args, canvasElement }) => {
		const canvas = within(canvasElement);
		const body = within(document.body);

		await userEvent.click(
			canvas.getByRole("button", { name: "Filter agents" }),
		);
		const dialog = await body.findByRole("dialog", { name: "Filter agents" });
		await userEvent.click(
			within(dialog).getByRole("checkbox", { name: "Unread" }),
		);

		expect(
			within(dialog).getByRole("checkbox", { name: "Unread" }),
		).toBeChecked();
		expect(
			within(dialog).getByRole("checkbox", { name: "Read" }),
		).not.toBeChecked();

		await userEvent.click(
			within(dialog).getByRole("button", { name: "Apply" }),
		);

		await expect(args.onFiltersChange).toHaveBeenCalledWith({
			archiveStatus: "active",
			groupBy: "date",
			prStatuses: [],
			chatStatuses: ["unread"],
		});
	},
};

export const EscapeClosesPopover: Story = {
	play: async ({ canvasElement }) => {
		const canvas = within(canvasElement);
		const body = within(document.body);

		await userEvent.click(
			canvas.getByRole("button", { name: "Filter agents" }),
		);
		await body.findByRole("dialog", { name: "Filter agents" });
		await userEvent.keyboard("{Escape}");

		await waitFor(() => {
			expect(
				body.queryByRole("dialog", { name: "Filter agents" }),
			).not.toBeInTheDocument();
		});
	},
};

export const SearchFiltersOptions: Story = {
	play: async ({ canvasElement }) => {
		const canvas = within(canvasElement);
		const body = within(document.body);

		await userEvent.click(
			canvas.getByRole("button", { name: "Filter agents" }),
		);
		const dialog = await body.findByRole("dialog", { name: "Filter agents" });
		await userEvent.type(
			within(dialog).getByRole("textbox", { name: "Search filters" }),
			"merged",
		);

		await expect(
			within(dialog).getByRole("checkbox", { name: "Merged" }),
		).toBeVisible();
		expect(
			within(dialog).queryByRole("checkbox", { name: "Draft" }),
		).not.toBeInTheDocument();
		expect(
			within(dialog).queryByRole("checkbox", { name: "Unread" }),
		).not.toBeInTheDocument();
		expect(
			within(dialog).queryByRole("radio", { name: "Archived" }),
		).not.toBeInTheDocument();
	},
};
