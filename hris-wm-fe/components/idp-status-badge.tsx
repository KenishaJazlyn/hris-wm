const tone:Record<string,string>={Draft:"neutral",Submitted:"info","Under Review":"info","Need Revision":"warning",Approved:"success",Rejected:"danger"};
export function IDPStatusBadge({status}:{status:string}){return <span className="idp-status-badge" data-tone={tone[status]??"neutral"}>{status}</span>}
