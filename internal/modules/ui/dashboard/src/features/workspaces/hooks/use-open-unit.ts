import { useNavigate } from "@tanstack/react-router"

/** useOpenUnit gives the function that opens the page of one of a workspace's services or resources, on a tab. */
export function useOpenUnit(workspace: string) {
  const navigate = useNavigate()

  return (unit: string, tab?: string) => {
    void navigate({ to: "/workspaces/$name/units/$unit", params: { name: workspace, unit }, search: { tab } })
  }
}
