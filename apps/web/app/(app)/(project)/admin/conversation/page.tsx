import { AdminConversationPage, AdminFilesPage } from "@/features/admin";

export default function Page() {
  return (
    <>
      <AdminConversationPage />
      <div id="files">
        <AdminFilesPage />
      </div>
    </>
  );
}
