import DirectoryEmployeeForm from "@/components/directory-employee-form";
export default async function EditEmployeePage({params}:{params:Promise<{id:string}>}){const {id}=await params;return <DirectoryEmployeeForm employeeId={id}/>}
