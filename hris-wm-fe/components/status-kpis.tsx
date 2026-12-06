const labels:Record<string,string> = {Draft:"Draf",Submitted:"Diajukan",Pending:"Menunggu","Under Review":"Dalam Peninjauan","In Review":"Dalam Peninjauan","Need Revision":"Perlu Revisi",Approved:"Disetujui",Rejected:"Ditolak",Completed:"Selesai",Done:"Selesai",Open:"Dibuka",Hold:"Ditunda",Closed:"Ditutup",Hired:"Diterima","Not Selected":"Tidak Terpilih"};

export function StatusKpis({items,statuses,counts}: {items?:{status:string}[];statuses?:string[];counts?:Record<string,number>}) {
 const allStatuses = statuses ?? [...new Set(counts ? Object.keys(counts) : (items ?? []).map(item => item.status))];
 const total = counts ? Object.values(counts).reduce((sum,count) => sum + count,0) : items?.length ?? 0;
 return <div className="manpower-stats status-kpis" aria-label="Ringkasan status pengajuan">
  <div><small>Total Pengajuan</small><strong>{total}</strong></div>
  {allStatuses.map(status => <div key={status}><small>{labels[status] ?? status}</small><strong>{counts?.[status] ?? (items ?? []).filter(item => item.status === status).length}</strong></div>)}
 </div>;
}
