import { AdminUsersPage, AdminGroupsPage } from "@/features/admin";

export default function Page() {
  return (
    <>
      <AdminUsersPage />
      <div id="groups">
        <AdminGroupsPage />
      </div>
    </>
  );
}
