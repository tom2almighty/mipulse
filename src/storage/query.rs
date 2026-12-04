use super::{
    AggregatedRow, DAILY_BUCKET_MS, Dimension, FlowEdge, FlowKind, OverviewAnalyticsSnapshot,
    OverviewStats, OverviewTrendSnapshot, SortBy, Storage, TrafficBucketEntry, TrendPoint,
};
use crate::mihomo::{self, DNS_MODE_FAKE_IP, DNS_MODE_FAKE_IP_UNRESOLVED};
use anyhow::{Context, Result, anyhow};
use rusqlite::{params, params_from_iter};
use std::collections::HashMap;

impl Storage {
    pub fn query_aggregate(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<AggregatedRow>> {
        let mut merged: HashMap<String, AggregatedRow> = HashMap::new();

        if use_summary {
            let (sum_dim, label_col) = dim.summary_parts();
            let rows = self.query_daily_table(
                backend_id,
                sum_dim,
                label_col,
                None,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);

            let covered_end = self.summary_covered_end()?;
            let tail_start = covered_end.max(start_ms);
            if tail_start <= end_ms {
                let tail = self.query_buckets_table(
                    backend_id,
                    dim.column(),
                    None,
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )?;
                merge_rows(&mut merged, tail);
            }
        } else {
            let rows = self.query_buckets_table(
                backend_id,
                dim.column(),
                None,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let label = entry_dim_value(e, dim);
            if label.is_empty() {
                continue;
            }
            merge_one(&mut merged, label, e.upload, e.download, e.hit_count);
        }

        let mut list = sort_rows(merged);
        if dim == Dimension::Host && domain_grouping {
            list = group_hosts(list);
        }
        if dim == Dimension::Rule {
            list.retain(|r| r.label != mihomo::UNKNOWN_RULE_GROUP);
        }
        Ok(list)
    }

    pub fn available_drill_dims(
        dim: Dimension,
        use_summary: bool,
        primary_label: &str,
        domain_grouping: bool,
    ) -> Vec<Dimension> {
        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        if !use_summary {
            match dim {
                Dimension::Process => vec![
                    Dimension::Host,
                    Dimension::Outbound,
                    Dimension::Rule,
                    Dimension::SourceIp,
                ],
                Dimension::Host => {
                    if domain_grouping && !is_ip {
                        vec![
                            Dimension::Host,
                            Dimension::Process,
                            Dimension::Outbound,
                            Dimension::Rule,
                        ]
                    } else {
                        vec![
                            Dimension::Process,
                            Dimension::Outbound,
                            Dimension::Rule,
                            Dimension::SourceIp,
                        ]
                    }
                }
                Dimension::Outbound => vec![
                    Dimension::Process,
                    Dimension::Host,
                    Dimension::Rule,
                    Dimension::SourceIp,
                ],
                Dimension::Rule => vec![Dimension::Host, Dimension::Outbound, Dimension::Process],
                Dimension::SourceIp => {
                    vec![Dimension::Host, Dimension::Process, Dimension::Outbound]
                }
                Dimension::DnsMode => {
                    vec![Dimension::Host, Dimension::Process, Dimension::Outbound]
                }
            }
        } else {
            match dim {
                Dimension::Process => vec![Dimension::Host, Dimension::Outbound],
                Dimension::Host => {
                    if domain_grouping && !is_ip {
                        vec![Dimension::Host, Dimension::Process]
                    } else {
                        vec![Dimension::Process]
                    }
                }
                Dimension::Outbound => vec![Dimension::Host, Dimension::Process],
                Dimension::Rule => vec![Dimension::Host, Dimension::Outbound],
                Dimension::SourceIp | Dimension::DnsMode => vec![Dimension::Host],
            }
        }
    }

    pub fn query_substats(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        primary_label: &str,
        target_dim: Option<Dimension>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<AggregatedRow>> {
        let mut merged: HashMap<String, AggregatedRow> = HashMap::new();
        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        let avail = Self::available_drill_dims(dim, use_summary, primary_label, domain_grouping);
        let eff_target = target_dim
            .filter(|t| avail.contains(t))
            .or_else(|| avail.first().copied())
            .unwrap_or(if dim == Dimension::Host {
                Dimension::Process
            } else {
                Dimension::Host
            });

        let (extra_where, extra_params): (String, Vec<rusqlite::types::Value>) =
            if dim == Dimension::Host && domain_grouping && !is_ip {
                (
                    "(host = ? OR host LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                )
            } else {
                (
                    format!("{} = ?", dim.column()),
                    vec![primary_label.to_string().into()],
                )
            };
        let agg_col = eff_target.column();

        if use_summary {
            let (sum_dim, label_col, sum_where, sum_params): (
                &str,
                &str,
                String,
                Vec<rusqlite::types::Value>,
            ) = match (dim, eff_target) {
                (Dimension::Process, Dimension::Outbound) => (
                    "process_outbound",
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Outbound, Dimension::Process) => (
                    "process_outbound",
                    "label",
                    "secondary_label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Rule, Dimension::Outbound) => (
                    "rule_outbound",
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
                (Dimension::Host, Dimension::Host) if domain_grouping && !is_ip => (
                    "source_ip",
                    "secondary_label",
                    "(secondary_label = ? OR secondary_label LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                ),
                (Dimension::Host, Dimension::Process) => (
                    "process",
                    "label",
                    if domain_grouping && !is_ip {
                        "(secondary_label = ? OR secondary_label LIKE ?)".into()
                    } else {
                        "secondary_label = ?".into()
                    },
                    if domain_grouping && !is_ip {
                        vec![
                            primary_label.to_string().into(),
                            format!("%.{}", primary_label).into(),
                        ]
                    } else {
                        vec![primary_label.to_string().into()]
                    },
                ),
                _ => (
                    dim.summary_parts().0,
                    "secondary_label",
                    "label = ?".into(),
                    vec![primary_label.to_string().into()],
                ),
            };
            let rows = self.query_daily_table(
                backend_id,
                sum_dim,
                label_col,
                Some((&sum_where, &sum_params)),
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(start_ms);
            if tail_start <= end_ms {
                let tail = self.query_buckets_table(
                    backend_id,
                    agg_col,
                    Some((&extra_where, &extra_params)),
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )?;
                merge_rows(&mut merged, tail);
            }
        } else {
            let rows = self.query_buckets_table(
                backend_id,
                agg_col,
                Some((&extra_where, &extra_params)),
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )?;
            merge_rows(&mut merged, rows);
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let matches_primary = if dim == Dimension::Host && domain_grouping && !is_ip {
                e.host == primary_label || e.host.ends_with(&format!(".{primary_label}"))
            } else {
                entry_dim_value(e, dim) == primary_label
            };
            if !matches_primary {
                continue;
            }
            let val = entry_dim_value(e, eff_target);
            if !val.is_empty() {
                merge_one(&mut merged, val, e.upload, e.download, e.hit_count);
            }
        }

        let mut list = sort_rows(merged);
        if eff_target == Dimension::Host && dim != Dimension::Host && domain_grouping {
            list = group_hosts(list);
        }
        if eff_target == Dimension::Rule {
            list.retain(|r| r.label != mihomo::UNKNOWN_RULE_GROUP);
        }
        Ok(list)
    }

    pub fn query_overview(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewStats> {
        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            None,
            None,
            buffer,
        )
    }

    fn build_overview_from_dns(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        domain_grouping: bool,
        exclude_direct: bool,
        dns_rows: &[AggregatedRow],
        known_process_count: Option<usize>,
        known_host_count: Option<usize>,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewStats> {
        let mut stats = OverviewStats::default();
        for r in dns_rows {
            stats.total_upload += r.upload;
            stats.total_download += r.download;
            stats.total_bytes += r.total;
            match r.label.as_str() {
                DNS_MODE_FAKE_IP => {
                    stats.fake_ip_upload += r.upload;
                    stats.fake_ip_download += r.download;
                    stats.fake_ip_bytes += r.total;
                }
                DNS_MODE_FAKE_IP_UNRESOLVED => {
                    stats.fake_ip_upload += r.upload;
                    stats.fake_ip_download += r.download;
                    stats.fake_ip_bytes += r.total;
                    stats.unresolved_fake_ip_bytes += r.total;
                }
                _ => {
                    stats.normal_bytes += r.total;
                }
            }
        }
        if stats.total_bytes > 0 {
            stats.fake_ip_ratio = stats.fake_ip_bytes as f64 / stats.total_bytes as f64;
        }
        stats.process_count = match known_process_count {
            Some(c) => c,
            None => self
                .query_aggregate(
                    backend_id,
                    Dimension::Process,
                    start_ms,
                    end_ms,
                    use_summary,
                    "",
                    false,
                    exclude_direct,
                    buffer,
                )?
                .len(),
        };
        stats.host_count = match known_host_count {
            Some(c) => c,
            None => self
                .query_aggregate(
                    backend_id,
                    Dimension::Host,
                    start_ms,
                    end_ms,
                    use_summary,
                    "",
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?
                .len(),
        };
        Ok(stats)
    }

    pub fn query_overview_trend_snapshot(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        breakdown_dim: Dimension,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewTrendSnapshot> {
        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        let mut breakdown_rows = self.query_aggregate(
            backend_id,
            breakdown_dim,
            start_ms,
            end_ms,
            use_summary,
            dns_filter,
            domain_grouping && breakdown_dim == Dimension::Host,
            exclude_direct,
            buffer,
        )?;
        let known_process_count = if dns_filter.is_empty() && breakdown_dim == Dimension::Process {
            Some(breakdown_rows.len())
        } else {
            None
        };
        let known_host_count = if dns_filter.is_empty() && breakdown_dim == Dimension::Host {
            Some(breakdown_rows.len())
        } else {
            None
        };
        breakdown_rows.truncate(12);
        let overview = self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            known_process_count,
            known_host_count,
            buffer,
        )?;
        let trend = self.query_trend(
            backend_id,
            start_ms,
            end_ms,
            bucket_ms,
            use_summary,
            dns_filter,
            exclude_direct,
            buffer,
        )?;
        Ok(OverviewTrendSnapshot {
            overview,
            dns_rows,
            trend,
            breakdown_rows,
        })
    }

    pub fn query_overview_analytics_snapshot(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dim: Dimension,
        drill_dim: Option<Dimension>,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        selected_label: Option<&str>,
        is_compact: bool,
        sort_by: SortBy,
        flow_kind: Option<FlowKind>,
        buffer: &[TrafficBucketEntry],
    ) -> Result<OverviewAnalyticsSnapshot> {
        let mut rows = self.query_aggregate(
            backend_id,
            dim,
            start_ms,
            end_ms,
            use_summary,
            dns_filter,
            domain_grouping,
            exclude_direct,
            buffer,
        )?;
        sort_rows_by(&mut rows, sort_by);

        let known_process_count = if dns_filter.is_empty() && dim == Dimension::Process {
            Some(rows.len())
        } else {
            None
        };
        let known_host_count = if dns_filter.is_empty() && dim == Dimension::Host {
            Some(rows.len())
        } else {
            None
        };

        let explicit_sel = selected_label
            .filter(|lbl| rows.iter().any(|r| r.label == *lbl))
            .map(str::to_string);
        let effective_sel = if is_compact {
            explicit_sel
        } else {
            explicit_sel.or_else(|| rows.first().map(|r| r.label.clone()))
        };

        let available_drill_dims = match effective_sel.as_deref() {
            Some(lbl) => Self::available_drill_dims(dim, use_summary, lbl, domain_grouping),
            None => Vec::new(),
        };
        let active_drill_dim = drill_dim
            .filter(|d| available_drill_dims.contains(d))
            .or_else(|| available_drill_dims.first().copied());

        let (mut substats, entity_trend) = match effective_sel.as_deref() {
            Some(lbl) => {
                let sub = self.query_substats(
                    backend_id,
                    dim,
                    lbl,
                    active_drill_dim,
                    start_ms,
                    end_ms,
                    use_summary,
                    dns_filter,
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?;
                let et = self.query_entity_trend(
                    backend_id,
                    dim,
                    lbl,
                    start_ms,
                    end_ms,
                    bucket_ms,
                    use_summary,
                    dns_filter,
                    domain_grouping,
                    exclude_direct,
                    buffer,
                )?;
                (sub, et)
            }
            None => (Vec::new(), Vec::new()),
        };
        sort_rows_by(&mut substats, sort_by);

        let flow_edges = match flow_kind {
            Some(kind) => self.query_flow_edges(
                backend_id,
                kind,
                start_ms,
                end_ms,
                use_summary,
                dns_filter,
                domain_grouping,
                exclude_direct,
                buffer,
            )?,
            None => Vec::new(),
        };

        let dns_rows = self.query_aggregate(
            backend_id,
            Dimension::DnsMode,
            start_ms,
            end_ms,
            use_summary,
            "",
            false,
            exclude_direct,
            buffer,
        )?;
        let overview = self.build_overview_from_dns(
            backend_id,
            start_ms,
            end_ms,
            use_summary,
            domain_grouping,
            exclude_direct,
            &dns_rows,
            known_process_count,
            known_host_count,
            buffer,
        )?;

        Ok(OverviewAnalyticsSnapshot {
            overview,
            rows,
            effective_sel,
            substats,
            entity_trend,
            available_drill_dims,
            active_drill_dim,
            flow_edges,
        })
    }

    fn resolve_trend_window(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        mut bucket_ms: i64,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Option<(i64, i64)>> {
        if bucket_ms <= 0 {
            return Err(anyhow!("bucket_ms must be positive"));
        }
        let mut effective_start = start_ms;
        if effective_start <= 0 {
            let earliest = self.earliest_ts(backend_id, buffer)?;
            if earliest == 0 {
                return Ok(None);
            }
            effective_start = earliest;
            if end_ms - effective_start > 365 * DAILY_BUCKET_MS && bucket_ms < 7 * DAILY_BUCKET_MS {
                bucket_ms = 7 * DAILY_BUCKET_MS;
            } else if bucket_ms < DAILY_BUCKET_MS {
                bucket_ms = DAILY_BUCKET_MS;
            }
        }
        Ok(Some((effective_start, bucket_ms)))
    }

    pub fn query_trend(
        &self,
        backend_id: Option<i64>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<TrendPoint>> {
        let Some((effective_start, bucket_ms)) =
            self.resolve_trend_window(backend_id, start_ms, end_ms, bucket_ms, buffer)?
        else {
            return Ok(Vec::new());
        };

        let mut map: HashMap<i64, TrendPoint> = HashMap::new();
        if use_summary {
            for p in self.query_trend_daily(
                backend_id,
                "total",
                None,
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(effective_start);
            if tail_start <= end_ms {
                for p in self.query_trend_buckets(
                    backend_id,
                    None,
                    tail_start,
                    end_ms,
                    bucket_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_trend(&mut map, p);
                }
            }
        } else {
            for p in self.query_trend_buckets(
                backend_id,
                None,
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }
        }

        for e in buffer {
            if !entry_matches_common(
                e,
                backend_id,
                effective_start,
                end_ms,
                dns_filter,
                exclude_direct,
            ) {
                continue;
            }
            let ts = (e.bucket_start / bucket_ms) * bucket_ms;
            merge_trend(
                &mut map,
                TrendPoint {
                    timestamp: ts,
                    upload: e.upload,
                    download: e.download,
                },
            );
        }

        Ok(finalize_trend_points(
            map,
            effective_start,
            end_ms,
            bucket_ms,
        ))
    }

    pub fn query_entity_trend(
        &self,
        backend_id: Option<i64>,
        dim: Dimension,
        primary_label: &str,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<TrendPoint>> {
        let Some((effective_start, bucket_ms)) =
            self.resolve_trend_window(backend_id, start_ms, end_ms, bucket_ms, buffer)?
        else {
            return Ok(Vec::new());
        };

        let is_ip = primary_label.parse::<std::net::IpAddr>().is_ok();
        let (bucket_clause, bucket_params): (String, Vec<rusqlite::types::Value>) =
            if dim == Dimension::Host && domain_grouping && !is_ip {
                (
                    "(host = ? OR host LIKE ?)".into(),
                    vec![
                        primary_label.to_string().into(),
                        format!("%.{}", primary_label).into(),
                    ],
                )
            } else {
                (
                    format!("{} = ?", dim.column()),
                    vec![primary_label.to_string().into()],
                )
            };

        let mut map: HashMap<i64, TrendPoint> = HashMap::new();
        if use_summary {
            let (sum_dim, daily_clause, daily_params): (&str, String, Vec<rusqlite::types::Value>) =
                if dim == Dimension::Host {
                    if domain_grouping && !is_ip {
                        (
                            "source_ip",
                            "(secondary_label = ? OR secondary_label LIKE ?)".into(),
                            vec![
                                primary_label.to_string().into(),
                                format!("%.{}", primary_label).into(),
                            ],
                        )
                    } else {
                        (
                            "source_ip",
                            "secondary_label = ?".into(),
                            vec![primary_label.to_string().into()],
                        )
                    }
                } else {
                    (
                        dim.summary_parts().0,
                        "label = ?".into(),
                        vec![primary_label.to_string().into()],
                    )
                };

            for p in self.query_trend_daily(
                backend_id,
                sum_dim,
                Some((&daily_clause, &daily_params)),
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(effective_start);
            if tail_start <= end_ms {
                for p in self.query_trend_buckets(
                    backend_id,
                    Some((&bucket_clause, &bucket_params)),
                    tail_start,
                    end_ms,
                    bucket_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_trend(&mut map, p);
                }
            }
        } else {
            for p in self.query_trend_buckets(
                backend_id,
                Some((&bucket_clause, &bucket_params)),
                effective_start,
                end_ms,
                bucket_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_trend(&mut map, p);
            }
        }

        for e in buffer {
            if !entry_matches_common(
                e,
                backend_id,
                effective_start,
                end_ms,
                dns_filter,
                exclude_direct,
            ) {
                continue;
            }
            let matches_primary = if dim == Dimension::Host && domain_grouping && !is_ip {
                e.host == primary_label || e.host.ends_with(&format!(".{primary_label}"))
            } else {
                entry_dim_value(e, dim) == primary_label
            };
            if !matches_primary {
                continue;
            }
            let ts = (e.bucket_start / bucket_ms) * bucket_ms;
            merge_trend(
                &mut map,
                TrendPoint {
                    timestamp: ts,
                    upload: e.upload,
                    download: e.download,
                },
            );
        }

        Ok(finalize_trend_points(
            map,
            effective_start,
            end_ms,
            bucket_ms,
        ))
    }

    pub fn query_flow_edges(
        &self,
        backend_id: Option<i64>,
        kind: FlowKind,
        start_ms: i64,
        end_ms: i64,
        use_summary: bool,
        dns_filter: &str,
        domain_grouping: bool,
        exclude_direct: bool,
        buffer: &[TrafficBucketEntry],
    ) -> Result<Vec<FlowEdge>> {
        let (bucket_src, bucket_dst, sum_dim, targets_host) = match kind {
            FlowKind::ProcessToOutbound => ("process", "outbound", "process_outbound", false),
            FlowKind::RuleToOutbound => ("rule_group", "outbound", "rule_outbound", false),
            FlowKind::ProcessToHost => ("process", "host", "process", true),
            FlowKind::OutboundToHost => ("outbound", "host", "outbound", true),
        };

        let mut merged: HashMap<(String, String), FlowEdge> = HashMap::new();
        let merge_edge = |map: &mut HashMap<(String, String), FlowEdge>,
                          mut src: String,
                          mut dst: String,
                          up: i64,
                          down: i64| {
            if src.is_empty() || dst.is_empty() {
                return;
            }
            if kind == FlowKind::RuleToOutbound && src == mihomo::UNKNOWN_RULE_GROUP {
                return;
            }
            if targets_host && domain_grouping {
                dst = mihomo::normalize_host(&dst);
            }
            src = src.trim().to_string();
            dst = dst.trim().to_string();
            if src.is_empty() || dst.is_empty() {
                return;
            }
            let entry = map.entry((src.clone(), dst.clone())).or_insert(FlowEdge {
                source: src,
                target: dst,
                upload: 0,
                download: 0,
                total: 0,
            });
            entry.upload += up;
            entry.download += down;
            entry.total += up + down;
        };

        if use_summary {
            let conn = self.conn.lock();
            let mut where_parts = vec![
                "dimension = ?".to_string(),
                "day_end > ?".to_string(),
                "day_start <= ?".to_string(),
            ];
            let mut vals: Vec<rusqlite::types::Value> =
                vec![sum_dim.to_string().into(), start_ms.into(), end_ms.into()];
            append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
            if exclude_direct {
                where_parts.push("is_direct = 0".into());
            }
            let sql = format!(
                "SELECT label, secondary_label, COALESCE(SUM(upload),0), COALESCE(SUM(download),0)
                 FROM traffic_daily WHERE {} GROUP BY label, secondary_label",
                where_parts.join(" AND ")
            );
            let mut stmt = conn.prepare(&sql)?;
            let rows = stmt.query_map(params_from_iter(vals), |r| {
                Ok((
                    r.get::<_, String>(0)?,
                    r.get::<_, String>(1)?,
                    r.get::<_, i64>(2)?,
                    r.get::<_, i64>(3)?,
                ))
            })?;
            for row in rows {
                let (s, t, u, d) = row?;
                merge_edge(&mut merged, s, t, u, d);
            }
            drop(stmt);
            drop(conn);

            let covered = self.summary_covered_end()?;
            let tail_start = covered.max(start_ms);
            if tail_start <= end_ms {
                for (s, t, u, d) in self.query_bucket_pairs(
                    backend_id,
                    bucket_src,
                    bucket_dst,
                    tail_start,
                    end_ms,
                    dns_filter,
                    exclude_direct,
                )? {
                    merge_edge(&mut merged, s, t, u, d);
                }
            }
        } else {
            for (s, t, u, d) in self.query_bucket_pairs(
                backend_id,
                bucket_src,
                bucket_dst,
                start_ms,
                end_ms,
                dns_filter,
                exclude_direct,
            )? {
                merge_edge(&mut merged, s, t, u, d);
            }
        }

        for e in buffer {
            if !entry_matches_common(e, backend_id, start_ms, end_ms, dns_filter, exclude_direct) {
                continue;
            }
            let (s, t) = match kind {
                FlowKind::ProcessToOutbound => (e.process.clone(), e.outbound.clone()),
                FlowKind::RuleToOutbound => (e.rule_group.clone(), e.outbound.clone()),
                FlowKind::ProcessToHost => (e.process.clone(), e.host.clone()),
                FlowKind::OutboundToHost => (e.outbound.clone(), e.host.clone()),
            };
            merge_edge(&mut merged, s, t, e.upload, e.download);
        }

        let mut list: Vec<FlowEdge> = merged.into_values().collect();
        list.sort_by(|a, b| {
            b.total
                .cmp(&a.total)
                .then_with(|| a.source.cmp(&b.source))
                .then_with(|| a.target.cmp(&b.target))
        });
        Ok(list)
    }

    fn query_bucket_pairs(
        &self,
        backend_id: Option<i64>,
        src_col: &str,
        dst_col: &str,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<(String, String, i64, i64)>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        let sql = format!(
            "SELECT {src_col}, {dst_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0)
             FROM traffic_buckets WHERE {} GROUP BY {src_col}, {dst_col}",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok((r.get(0)?, r.get(1)?, r.get(2)?, r.get(3)?))
        })?;
        let mut out = Vec::new();
        for r in rows {
            out.push(r?);
        }
        Ok(out)
    }

    fn query_trend_daily(
        &self,
        backend_id: Option<i64>,
        dimension: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<TrendPoint>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "dimension = ?".to_string(),
            "day_end > ?".to_string(),
            "day_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![
            bucket_ms.into(),
            bucket_ms.into(),
            dimension.to_string().into(),
            start_ms.into(),
            end_ms.into(),
        ];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push("is_direct = 0".into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT ((day_start / ?) * ?) AS b, COALESCE(SUM(upload), 0), COALESCE(SUM(download), 0)
             FROM traffic_daily WHERE {} GROUP BY b ORDER BY b ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(TrendPoint {
                timestamp: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
            })
        })?;
        let mut pts = Vec::new();
        for row in rows {
            pts.push(row?);
        }
        Ok(pts)
    }

    fn query_trend_buckets(
        &self,
        backend_id: Option<i64>,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        bucket_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<TrendPoint>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![
            bucket_ms.into(),
            bucket_ms.into(),
            start_ms.into(),
            end_ms.into(),
        ];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT ((bucket_start / ?) * ?) AS b, COALESCE(SUM(upload), 0), COALESCE(SUM(download), 0)
             FROM traffic_buckets WHERE {} GROUP BY b ORDER BY b ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(TrendPoint {
                timestamp: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
            })
        })?;
        let mut pts = Vec::new();
        for row in rows {
            pts.push(row?);
        }
        Ok(pts)
    }

    fn earliest_ts(&self, backend_id: Option<i64>, buffer: &[TrafficBucketEntry]) -> Result<i64> {
        let mut min_ts = 0i64;
        let mut update = |v: i64| {
            if v > 0 && (min_ts == 0 || v < min_ts) {
                min_ts = v;
            }
        };
        let conn = self.conn.lock();
        let sum_min: Option<i64> = if let Some(bid) = backend_id {
            conn.query_row(
                "SELECT MIN(day_start) FROM traffic_daily WHERE backend_id = ?1",
                params![bid],
                |r| r.get(0),
            )?
        } else {
            conn.query_row("SELECT MIN(day_start) FROM traffic_daily", [], |r| r.get(0))?
        };
        if let Some(v) = sum_min {
            update(v);
        }
        let det_min: Option<i64> = if let Some(bid) = backend_id {
            conn.query_row(
                "SELECT MIN(bucket_start) FROM traffic_buckets WHERE backend_id = ?1",
                params![bid],
                |r| r.get(0),
            )?
        } else {
            conn.query_row("SELECT MIN(bucket_start) FROM traffic_buckets", [], |r| {
                r.get(0)
            })?
        };
        if let Some(v) = det_min {
            update(v);
        }
        for e in buffer {
            if backend_id.is_none() || backend_id == Some(e.backend_id) {
                update(e.bucket_start);
            }
        }
        Ok(min_ts)
    }

    fn query_buckets_table(
        &self,
        backend_id: Option<i64>,
        group_col: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<AggregatedRow>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "bucket_end > ?".to_string(),
            "bucket_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> = vec![start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push(SQL_BUCKET_NOT_DIRECT.into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT {group_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0),
                    COALESCE(SUM(upload + download),0), COALESCE(SUM(hit_count),0)
             FROM traffic_buckets
             WHERE {}
             GROUP BY {group_col}
             ORDER BY 4 DESC, 1 ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(AggregatedRow {
                label: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
                total: r.get(3)?,
                count: r.get(4)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }

    fn query_daily_table(
        &self,
        backend_id: Option<i64>,
        dim: &str,
        label_col: &str,
        extra: Option<(&str, &[rusqlite::types::Value])>,
        start_ms: i64,
        end_ms: i64,
        dns_filter: &str,
        exclude_direct: bool,
    ) -> Result<Vec<AggregatedRow>> {
        let conn = self.conn.lock();
        let mut where_parts = vec![
            "dimension = ?".to_string(),
            "day_end > ?".to_string(),
            "day_start <= ?".to_string(),
        ];
        let mut vals: Vec<rusqlite::types::Value> =
            vec![dim.to_string().into(), start_ms.into(), end_ms.into()];
        append_backend_and_dns(&mut where_parts, &mut vals, backend_id, dns_filter);
        if exclude_direct {
            where_parts.push("is_direct = 0".into());
        }
        if let Some((clause, extra_vals)) = extra {
            where_parts.push(clause.to_string());
            vals.extend(extra_vals.iter().cloned());
        }
        let sql = format!(
            "SELECT {label_col}, COALESCE(SUM(upload),0), COALESCE(SUM(download),0),
                    COALESCE(SUM(upload + download),0), COALESCE(SUM(hit_count),0)
             FROM traffic_daily
             WHERE {}
             GROUP BY {label_col}
             ORDER BY 4 DESC, 1 ASC",
            where_parts.join(" AND ")
        );
        let mut stmt = conn.prepare(&sql)?;
        let rows = stmt.query_map(params_from_iter(vals), |r| {
            Ok(AggregatedRow {
                label: r.get(0)?,
                upload: r.get(1)?,
                download: r.get(2)?,
                total: r.get(3)?,
                count: r.get(4)?,
            })
        })?;
        let mut out = Vec::new();
        for row in rows {
            out.push(row?);
        }
        Ok(out)
    }
}

const SQL_BUCKET_NOT_DIRECT: &str =
    "NOT (UPPER(outbound) = 'DIRECT' OR LOWER(chains_json) LIKE '%\"direct\"%')";

fn entry_is_direct(e: &TrafficBucketEntry) -> bool {
    e.outbound.eq_ignore_ascii_case(mihomo::DIRECT_OUTBOUND)
        || e.chains_json.to_ascii_lowercase().contains("\"direct\"")
}

fn sort_rows_by(rows: &mut [AggregatedRow], sort_by: SortBy) {
    rows.sort_by(|a, b| {
        sort_by
            .value(b)
            .cmp(&sort_by.value(a))
            .then_with(|| b.total.cmp(&a.total))
            .then_with(|| a.label.cmp(&b.label))
    });
}

fn append_backend_and_dns(
    where_parts: &mut Vec<String>,
    vals: &mut Vec<rusqlite::types::Value>,
    backend_id: Option<i64>,
    dns_filter: &str,
) {
    if let Some(bid) = backend_id
        && bid > 0
    {
        where_parts.push("backend_id = ?".into());
        vals.push(bid.into());
    }
    match dns_filter.trim().to_ascii_lowercase().as_str() {
        "" | "all" => {}
        DNS_MODE_FAKE_IP => {
            where_parts.push("dns_mode IN (?, ?)".into());
            vals.push(DNS_MODE_FAKE_IP.to_string().into());
            vals.push(DNS_MODE_FAKE_IP_UNRESOLVED.to_string().into());
        }
        other => {
            where_parts.push("dns_mode = ?".into());
            vals.push(other.to_string().into());
        }
    }
}

fn entry_matches_common(
    e: &TrafficBucketEntry,
    backend_id: Option<i64>,
    start_ms: i64,
    end_ms: i64,
    dns_filter: &str,
    exclude_direct: bool,
) -> bool {
    if let Some(bid) = backend_id
        && bid > 0
        && e.backend_id != bid
    {
        return false;
    }
    if !(e.bucket_end > start_ms && e.bucket_start <= end_ms) {
        return false;
    }
    if exclude_direct && entry_is_direct(e) {
        return false;
    }
    match dns_filter.trim().to_ascii_lowercase().as_str() {
        "" | "all" => true,
        DNS_MODE_FAKE_IP => mihomo::is_fake_ip_mode(&e.dns_mode),
        other => e.dns_mode == other,
    }
}

fn entry_dim_value(e: &TrafficBucketEntry, dim: Dimension) -> String {
    match dim {
        Dimension::Process => e.process.clone(),
        Dimension::Host => e.host.clone(),
        Dimension::Outbound => e.outbound.clone(),
        Dimension::Rule => e.rule_group.clone(),
        Dimension::SourceIp => e.source_ip.clone(),
        Dimension::DnsMode => e.dns_mode.clone(),
    }
}

fn merge_one(
    map: &mut HashMap<String, AggregatedRow>,
    label: String,
    upload: i64,
    download: i64,
    count: i64,
) {
    let entry = map.entry(label.clone()).or_insert(AggregatedRow {
        label,
        upload: 0,
        download: 0,
        total: 0,
        count: 0,
    });
    entry.upload += upload;
    entry.download += download;
    entry.total += upload + download;
    entry.count += count;
}

fn merge_rows(map: &mut HashMap<String, AggregatedRow>, rows: Vec<AggregatedRow>) {
    for r in rows {
        merge_one(map, r.label, r.upload, r.download, r.count);
    }
}

fn sort_rows(map: HashMap<String, AggregatedRow>) -> Vec<AggregatedRow> {
    let mut list: Vec<AggregatedRow> = map.into_values().collect();
    list.sort_by(|a, b| b.total.cmp(&a.total).then_with(|| a.label.cmp(&b.label)));
    list
}

fn group_hosts(rows: Vec<AggregatedRow>) -> Vec<AggregatedRow> {
    let mut map: HashMap<String, AggregatedRow> = HashMap::new();
    for r in rows {
        let key = mihomo::normalize_host(&r.label);
        merge_one(&mut map, key, r.upload, r.download, r.count);
    }
    sort_rows(map)
}

fn merge_trend(map: &mut HashMap<i64, TrendPoint>, p: TrendPoint) {
    let entry = map.entry(p.timestamp).or_insert(TrendPoint {
        timestamp: p.timestamp,
        upload: 0,
        download: 0,
    });
    entry.upload += p.upload;
    entry.download += p.download;
}

fn finalize_trend_points(
    mut map: HashMap<i64, TrendPoint>,
    effective_start: i64,
    end_ms: i64,
    bucket_ms: i64,
) -> Vec<TrendPoint> {
    let aligned_start = (effective_start / bucket_ms) * bucket_ms;
    let mut points = Vec::new();
    let mut t = aligned_start;
    while t <= end_ms {
        points.push(map.remove(&t).unwrap_or(TrendPoint {
            timestamp: t,
            upload: 0,
            download: 0,
        }));
        t += bucket_ms;
    }
    points
}

/// Parse optional `YYYY-MM-DD` local calendar dates into inclusive UTC millisecond bounds.
pub fn parse_date_range_ms(start_str: &str, end_str: &str) -> Result<(Option<i64>, Option<i64>)> {
    use chrono::{Local, NaiveDate, TimeZone};

    let parse_start = |raw: &str| -> Result<Option<i64>> {
        let t = raw.trim();
        if t.is_empty() {
            return Ok(None);
        }
        let d = NaiveDate::parse_from_str(t, "%Y-%m-%d")
            .with_context(|| format!("Invalid start date '{t}' (expected YYYY-MM-DD)"))?;
        let dt = d
            .and_hms_opt(0, 0, 0)
            .ok_or_else(|| anyhow!("Invalid start time"))?;
        let local = Local
            .from_local_datetime(&dt)
            .earliest()
            .ok_or_else(|| anyhow!("Cannot resolve local start date"))?;
        Ok(Some(local.timestamp_millis()))
    };

    let parse_end = |raw: &str| -> Result<Option<i64>> {
        let t = raw.trim();
        if t.is_empty() {
            return Ok(None);
        }
        let d = NaiveDate::parse_from_str(t, "%Y-%m-%d")
            .with_context(|| format!("Invalid end date '{t}' (expected YYYY-MM-DD)"))?;
        let dt = d
            .and_hms_milli_opt(23, 59, 59, 999)
            .ok_or_else(|| anyhow!("Invalid end time"))?;
        let local = Local
            .from_local_datetime(&dt)
            .latest()
            .ok_or_else(|| anyhow!("Cannot resolve local end date"))?;
        Ok(Some(local.timestamp_millis()))
    };

    let start = parse_start(start_str)?;
    let end = parse_end(end_str)?;
    if let (Some(s), Some(e)) = (start, end)
        && s > e
    {
        return Err(anyhow!("Start date must be on or before end date"));
    }
    Ok((start, end))
}
